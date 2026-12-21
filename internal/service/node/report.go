package nodesvc

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"maps"
	"math"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/app/online"
	"github.com/linusxiong/ggboard/internal/app/traffic"
	"github.com/linusxiong/ggboard/internal/model"
	usersvc "github.com/linusxiong/ggboard/internal/service/user"
)

// ErrBadReport is returned for report bodies that are not valid JSON of the expected top-level shape.
var ErrBadReport = errors.New("nodesvc: invalid report body")

// Traffic is the raw upload/download of one user in one report.
type Traffic = traffic.Usage

// MaxReportCount is the largest value accepted for one counter in one report (1 PiB). Larger values cannot be
// real traffic since the last push; accepting them lets a single report overflow the int64 usage counters.
const MaxReportCount = 1 << 50

// parseCount parses a JSON number token as a non-negative int64 (fractions truncated). Strings, negatives,
// non-finite and out-of-range (> MaxReportCount) values are rejected.
func parseCount(raw json.RawMessage) (int64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || (s[0] != '-' && (s[0] < '0' || s[0] > '9')) {
		return 0, false
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return i, i >= 0 && i <= MaxReportCount
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > MaxReportCount {
		return 0, false
	}
	return int64(f), true
}

// ParseUserID parses a decimal user or node id: > 0 and ≤ MaxInt64 (ids are signed BIGINT in every dialect, and
// database/sql cannot bind a uint64 with the high bit set, which would fail the whole traffic flush).
func ParseUserID(s string) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(s), 10, 63)
	return id, err == nil && id > 0
}

// parseID parses a JSON number token as a user id (> 0, ≤ MaxInt64, integral).
func parseID(raw json.RawMessage) (uint64, bool) { return ParseUserID(string(raw)) }

// topLevel returns the first non-space byte of body (0 when empty).
func topLevel(body []byte) byte {
	b := bytes.TrimSpace(body)
	if len(b) == 0 {
		return 0
	}
	return b[0]
}

func isEmptyArray(body []byte) bool {
	b := bytes.TrimSpace(body)
	if len(b) < 2 || b[0] != '[' {
		return false
	}
	return len(bytes.TrimSpace(b[1:len(b)-1])) == 0 && b[len(b)-1] == ']'
}

func isNull(body []byte) bool { return string(bytes.TrimSpace(body)) == "null" }

// ParseUniProxyPush parses a UniProxy push body {"<uid>":[up,down]} (the literal [] is empty). Entries whose
// key is not a uint64 > 0 or whose value is not a 2-element array of finite numbers ≥ 0 are dropped; of several
// entries for one user the last one counts. The body is read as a stream: a report has one entry per active user.
func ParseUniProxyPush(body []byte) (map[uint64]Traffic, error) {
	if isEmptyArray(body) {
		return map[uint64]Traffic{}, nil
	}
	if topLevel(body) != '{' {
		return nil, ErrBadReport
	}
	out := make(map[uint64]Traffic, len(body)/pushEntrySize)
	d := jsontext.NewDecoder(bytes.NewBuffer(body), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	if _, err := d.ReadToken(); err != nil { // the '{' seen above
		return nil, ErrBadReport
	}
	for d.PeekKind() != '}' {
		name, err := d.ReadToken()
		if err != nil {
			return nil, ErrBadReport
		}
		uid, okID := ParseUserID(name.String())
		t, ok, err := readPair(d)
		if err != nil {
			return nil, ErrBadReport
		}
		switch {
		case !okID:
		case ok:
			out[uid] = t
		default:
			delete(out, uid) // an invalid entry replaces an earlier one of the same user, too
		}
	}
	if _, err := d.ReadToken(); err != nil { // the closing '}'
		return nil, ErrBadReport
	}
	if _, err := d.ReadToken(); !errors.Is(err, io.EOF) { // nothing may follow
		return nil, ErrBadReport
	}
	return out, nil
}

// pushEntrySize is about how long one entry of a push body is (`"12345":[123456789,1234567890],`).
const pushEntrySize = 32

// readPair reads the next value of d; ok reports whether it is [up,down]. err is a syntax error.
func readPair(d *jsontext.Decoder) (t Traffic, ok bool, err error) {
	if d.PeekKind() != '[' {
		return t, false, d.SkipValue()
	}
	if _, err := d.ReadToken(); err != nil {
		return t, false, err
	}
	n, ok := 0, true
	for d.PeekKind() != ']' {
		raw, err := d.ReadValue()
		if err != nil {
			return t, false, err
		}
		v, valid := parseCount(raw)
		switch n++; n {
		case 1:
			t.Up = v
		case 2:
			t.Down = v
		}
		ok = ok && valid
	}
	_, err = d.ReadToken()
	return t, ok && n == 2, err
}

// jsonCount is a counter field of a soga report: set when the field is present, ok when it is a valid counter.
type jsonCount struct {
	v       int64
	set, ok bool
}

// UnmarshalJSON never fails: an invalid counter drops its entry, not the report.
func (c *jsonCount) UnmarshalJSON(raw []byte) error {
	c.v, c.ok = parseCount(raw)
	c.set = true
	return nil
}

// jsonID is an id field of a soga report (0 = missing or invalid).
type jsonID uint64

// UnmarshalJSON never fails: an invalid id drops its entry, not the report.
func (id *jsonID) UnmarshalJSON(raw []byte) error {
	v, _ := parseID(raw)
	*id = jsonID(v)
	return nil
}

// ParseSogaTraffic parses a soga traffic body [{"id":uid,"u":bytes,"d":bytes}] (null and [] are empty).
// Entries with id ≤ 0 or invalid/negative values are dropped; duplicate ids are summed.
func ParseSogaTraffic(body []byte) (map[uint64]Traffic, error) {
	type item struct {
		ID jsonID    `json:"id"`
		U  jsonCount `json:"u"`
		D  jsonCount `json:"d"`
	}
	items, err := sogaItems[item](body)
	if err != nil {
		return nil, err
	}
	out := make(map[uint64]Traffic, len(items))
	for _, e := range items {
		if e.ID == 0 || e.U.set && !e.U.ok || e.D.set && !e.D.ok {
			continue
		}
		t := out[uint64(e.ID)]
		t.Up = satAdd(t.Up, e.U.v)
		t.Down = satAdd(t.Down, e.D.v)
		out[uint64(e.ID)] = t
	}
	return out, nil
}

func satAdd(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// sogaArray decodes a soga POST body that must be a JSON array (null and [] are empty).
func sogaArray(body []byte) ([]json.RawMessage, error) {
	if isNull(body) {
		return nil, nil
	}
	if topLevel(body) != '[' {
		return nil, ErrBadReport
	}
	var items []json.RawMessage
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, ErrBadReport
	}
	return items, nil
}

// sogaItems decodes a soga POST body like sogaArray, straight into a slice of T. An element that is not a JSON object
// is left zero (encoding/json reports it and decodes the rest), so T's zero value must mean "drop".
func sogaItems[T any](body []byte) ([]T, error) {
	if isNull(body) {
		return nil, nil
	}
	if topLevel(body) != '[' {
		return nil, ErrBadReport
	}
	var items []T
	var mismatch *json.UnmarshalTypeError
	if err := json.Unmarshal(body, &items); err != nil && !errors.As(err, &mismatch) {
		return nil, ErrBadReport
	}
	return items, nil
}

// NormalizeIP strips a port ("1.2.3.4:5", "[2001:db8::1]:443") and brackets from a reported address.
func NormalizeIP(s string) string {
	s = strings.TrimSpace(s)
	if host, _, err := net.SplitHostPort(s); err == nil {
		return host
	}
	return strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
}

// Bounds on alive reports: an entry longer than MaxAliveIPLen is not an address (the longest IPv6 text form with a
// zone and a node-id suffix is well below it), and one user cannot be online from more than MaxAliveIPsPerUser
// addresses on one node. Both keep a misbehaving node from growing the in-memory online store without limit.
const (
	MaxAliveIPLen      = 64
	MaxAliveIPsPerUser = 256
)

// AliveIP returns the canonical form of one reported alive address (docs/NODE_PROTOCOLS.md §2.4): an IP address,
// optionally with a port ("1.2.3.4:5", "[2001:db8::1]:443") or with the "_<node id>" suffix V2bX releases up to
// late 2023 append ("1.2.3.4_12"). IPv4-mapped IPv6 becomes IPv4 and a zone is dropped, so one address has one
// spelling and a node cannot count one device several times. ok is false for anything else: every entry counts as a
// device against the user's device_limit on every node, so free-form strings are refused.
func AliveIP(raw string) (ip string, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > MaxAliveIPLen {
		return "", false
	}
	if i := strings.LastIndexByte(s, '_'); i > 0 && i < len(s)-1 && strings.Trim(s[i+1:], "0123456789") == "" {
		s = s[:i]
	}
	addr, err := netip.ParseAddr(NormalizeIP(s))
	if err != nil {
		return "", false
	}
	return addr.Unmap().WithZone("").String(), true
}

// AliveReport is a parsed alive report: the canonical addresses per user, and the entries dropped because they are
// not IP addresses (RecordAlive logs them once per report).
type AliveReport struct {
	IPs     map[uint64][]string
	Invalid int    // number of dropped entries
	Sample  string // the first dropped entry (at most MaxAliveIPLen bytes), for the log
}

// normalize canonicalizes, de-duplicates and bounds the alive addresses of one user, counting the entries that are
// not addresses.
func (r *AliveReport) normalize(ips []string) []string {
	seen := make(map[string]struct{}, min(len(ips), MaxAliveIPsPerUser))
	out := make([]string, 0, min(len(ips), MaxAliveIPsPerUser))
	for _, raw := range ips {
		if len(out) == MaxAliveIPsPerUser {
			break
		}
		ip, ok := AliveIP(raw)
		if !ok {
			if r.Invalid++; r.Sample == "" {
				s := strings.TrimSpace(raw)
				r.Sample = strings.ToValidUTF8(s[:min(len(s), MaxAliveIPLen)], "")
			}
			continue
		}
		if _, dup := seen[ip]; !dup {
			seen[ip] = struct{}{}
			out = append(out, ip)
		}
	}
	return out
}

// stringsOf decodes a JSON array of strings, skipping non-string entries.
func stringsOf(raw json.RawMessage) []string {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		var s string
		if json.Unmarshal(it, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

// ParseUniProxyAlive parses {"<uid>":["ip",...]} (the literal [] is empty). Addresses are canonicalized (AliveIP)
// and de-duplicated; other entries are dropped and counted.
func ParseUniProxyAlive(body []byte) (AliveReport, error) {
	out := AliveReport{IPs: map[uint64][]string{}}
	if isEmptyArray(body) {
		return out, nil
	}
	if topLevel(body) != '{' {
		return AliveReport{}, ErrBadReport
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return AliveReport{}, ErrBadReport
	}
	for k, v := range m {
		uid, ok := ParseUserID(k)
		if !ok {
			continue
		}
		out.IPs[uid] = out.normalize(stringsOf(v))
	}
	return out, nil
}

// ParseSogaAlive parses [{"id":uid,"ips":["ip"]}] (null and [] are empty). Duplicate ids are merged; addresses are
// handled as in ParseUniProxyAlive.
func ParseSogaAlive(body []byte) (AliveReport, error) {
	out := AliveReport{IPs: map[uint64][]string{}}
	items, err := sogaArray(body)
	if err != nil {
		return AliveReport{}, err
	}
	for _, raw := range items {
		var e struct {
			ID  json.RawMessage `json:"id"`
			IPs json.RawMessage `json:"ips"`
		}
		if json.Unmarshal(raw, &e) != nil {
			continue
		}
		uid, ok := parseID(e.ID)
		if !ok {
			continue
		}
		out.IPs[uid] = out.normalize(append(out.IPs[uid], stringsOf(e.IPs)...))
	}
	return out, nil
}

// StatusError reports a missing or invalid field of a status body.
type StatusError struct{ Field string }

func (e *StatusError) Error() string { return "invalid status field: " + e.Field }

// ParseStatus parses a node status body {"cpu":float,"mem":{"total","used"},"swap":{…},"disk":{…},"uptime":s}
// into an online.Load (mem/swap/disk as used/total percentages). With strict (UniProxy), cpu, mem, swap and disk
// are required; soga bodies may omit fields (treated as 0).
func ParseStatus(body []byte, strict bool) (online.Load, error) {
	if topLevel(body) != '{' {
		return online.Load{}, ErrBadReport
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return online.Load{}, ErrBadReport
	}
	var load online.Load
	if raw, ok := m["cpu"]; ok && !isNull(raw) {
		var cpu float64
		if json.Unmarshal(raw, &cpu) != nil || math.IsNaN(cpu) || cpu < 0 {
			return load, &StatusError{Field: "cpu"}
		}
		load.CPU = min(cpu, 100)
	} else if strict {
		return load, &StatusError{Field: "cpu"}
	}
	for _, f := range []struct {
		name string
		dst  *float64
	}{{"mem", &load.Mem}, {"swap", &load.Swap}, {"disk", &load.Disk}} {
		raw, ok := m[f.name]
		if !ok || isNull(raw) {
			if strict {
				return load, &StatusError{Field: f.name}
			}
			continue
		}
		var u struct {
			Total *float64 `json:"total"`
			Used  *float64 `json:"used"`
		}
		if json.Unmarshal(raw, &u) != nil || (strict && (u.Total == nil || u.Used == nil)) {
			return load, &StatusError{Field: f.name}
		}
		if u.Total != nil && u.Used != nil {
			if *u.Total < 0 || *u.Used < 0 {
				return load, &StatusError{Field: f.name}
			}
			if *u.Total > 0 {
				*f.dst = math.Round(min(*u.Used / *u.Total * 100, 100)*100) / 100
			}
		}
	}
	if raw, ok := m["uptime"]; ok && !isNull(raw) {
		up, ok := parseCount(raw)
		if !ok {
			return load, &StatusError{Field: "uptime"}
		}
		load.Uptime = up
	}
	return load, nil
}

// servedChunk bounds the ids of one fallback query in Served (below every dialect's bound-parameter limit).
const servedChunk = 500

// Served returns the subset of ids that P serves (docs/NODE_PROTOCOLS.md §5.3): the users of P's /user list, plus
// users of groups(P) that stopped being available since the backend last pulled it (traffic used up, expired,
// banned), who still pay for what they used. Reports name any uid they like, and the node token proves only
// which node is calling, so every report is cut down to Served before it touches traffic or online state.
func (s *Service) Served(ctx context.Context, r *Resolved, ids []uint64) (map[uint64]bool, error) {
	out := make(map[uint64]bool, len(ids))
	if len(ids) == 0 || len(r.Groups) == 0 {
		return out, nil
	}
	users, err := s.AvailableUsers(ctx, r) // cached, ordered by id
	if err != nil {
		return nil, err
	}
	var rest []uint64
	for _, id := range ids {
		if _, ok := slices.BinarySearchFunc(users, id, func(u usersvc.NodeUser, id uint64) int { return cmp.Compare(u.ID, id) }); ok {
			out[id] = true
		} else if id <= math.MaxInt64 { // larger ids cannot be bound as query parameters (and no row has one)
			rest = append(rest, id)
		}
	}
	slices.Sort(rest)
	rest = slices.Compact(rest)
	for i := 0; i < len(rest); i += servedChunk {
		var found []uint64
		if err := s.a.DB.WithContext(ctx).Model(&model.User{}).
			Where("id IN ? AND group_id IN ?", rest[i:min(i+servedChunk, len(rest))], r.Groups).
			Pluck("id", &found).Error; err != nil {
			return nil, err
		}
		for _, id := range found {
			out[id] = true
		}
	}
	return out, nil
}

// keepServed drops the entries of users P does not serve, logging how many were dropped.
func keepServed[V any](ctx context.Context, s *Service, r *Resolved, report string, m map[uint64]V) (map[uint64]V, error) {
	served, err := s.Served(ctx, r, slices.Collect(maps.Keys(m)))
	if err != nil {
		return nil, err
	}
	if len(served) == len(m) {
		return m, nil
	}
	kept := make(map[uint64]V, len(served))
	for uid, v := range m {
		if served[uid] {
			kept[uid] = v
		}
	}
	s.a.Log.Warn("node report names users the node does not serve; ignored", "report", report, "node_id", r.P.ID,
		"ignored", len(m)-len(kept), "kept", len(kept))
	return kept, nil
}

// RecordTraffic charges a report to P (docs/NODE_PROTOCOLS.md §2.3/§5.3): entries of users P does not serve are
// dropped, raw bytes go to the traffic accumulator at P.rate, LastPushAt(P) = now and the kept uids become P's
// traffic users (also for empty reports).
func (s *Service) RecordTraffic(ctx context.Context, r *Resolved, entries map[uint64]Traffic) error {
	entries, err := keepServed(ctx, s, r, "traffic", entries)
	if err != nil {
		return err
	}
	s.a.Traffic.AddReport(r.P.ID, r.P.Rate, entries)
	s.a.Online.TouchPush(r.P.ID)
	s.a.Online.SetTrafficUsers(r.P.ID, slices.Collect(maps.Keys(entries)))
	return nil
}

// RecordAlive replaces the alive IPs of every reported user P serves; users not in the report keep their entries
// until the alive TTL expires (docs/NODE_PROTOCOLS.md §2.4). Other users are dropped: their alive IPs would count
// against their device limit on every node. Entries that were not IP addresses are logged once per report.
func (s *Service) RecordAlive(ctx context.Context, r *Resolved, rep AliveReport) error {
	if rep.Invalid > 0 {
		s.a.Log.Warn("node alive report has entries that are not IP addresses; dropped", "node_id", r.P.ID,
			"dropped", rep.Invalid, "example", rep.Sample)
	}
	alive, err := keepServed(ctx, s, r, "alive", rep.IPs)
	if err != nil {
		return err
	}
	for uid, ips := range alive {
		s.a.Online.SetAliveIPs(r.P.ID, uid, ips)
	}
	return nil
}

// RecordLoad stores the machine load reported by P.
func (s *Service) RecordLoad(r *Resolved, load online.Load) { s.a.Online.SetLoad(r.P.ID, load) }

// AuditHit is one soga audit-rule hit kept in memory for the admin node view.
type AuditHit struct {
	At      time.Time `json:"at"`
	NodeID  uint64    `json:"node_id"`
	UserID  uint64    `json:"user_id"`
	AuditID uint64    `json:"audit_id"`
	RouteID uint64    `json:"route_id"`
	Rule    string    `json:"rule"`
}

// AuditRingSize is the number of audit hits kept in memory.
const AuditRingSize = 1000

type auditRing struct {
	mu   sync.Mutex
	buf  []AuditHit
	next int
}

func (r *auditRing) add(h AuditHit) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buf) < AuditRingSize {
		r.buf = append(r.buf, h)
		return
	}
	r.buf[r.next] = h
	r.next = (r.next + 1) % AuditRingSize
}

// snapshot returns the hits newest first.
func (r *auditRing) snapshot() []AuditHit {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]AuditHit, 0, len(r.buf))
	for i := len(r.buf) - 1; i >= 0; i-- {
		out = append(out, r.buf[(r.next+i)%len(r.buf)])
	}
	return out
}

const auditRingKey = "nodesvc:audit_ring"

func (s *Service) ring() *auditRing {
	v := s.a.KV.Update(auditRingKey, -1, true, func(old any, ok bool) any {
		if r, isRing := old.(*auditRing); ok && isRing {
			return r
		}
		return &auditRing{}
	})
	return v.(*auditRing)
}

// AuditEntry is one element of a soga audit_log body.
type AuditEntry struct {
	UserID  uint64
	AuditID uint64
}

// ParseAuditLog parses [{"user_id":int,"audit_id":int}] (null and [] are empty); malformed entries are dropped.
func ParseAuditLog(body []byte) ([]AuditEntry, error) {
	items, err := sogaArray(body)
	if err != nil {
		return nil, err
	}
	out := make([]AuditEntry, 0, len(items))
	for _, raw := range items {
		var e struct {
			UserID  json.RawMessage `json:"user_id"`
			AuditID json.RawMessage `json:"audit_id"`
		}
		if json.Unmarshal(raw, &e) != nil {
			continue
		}
		uid, ok1 := parseID(e.UserID)
		aid, err := strconv.ParseUint(strings.TrimSpace(string(e.AuditID)), 10, 64)
		if !ok1 || err != nil {
			continue
		}
		out = append(out, AuditEntry{UserID: uid, AuditID: aid})
	}
	return out, nil
}

// RecordAudit logs every hit with slog.Warn and keeps it in the in-memory ring (docs/NODE_PROTOCOLS.md §3.7).
func (s *Service) RecordAudit(ctx context.Context, r *Resolved, entries []AuditEntry) error {
	if len(entries) == 0 {
		return nil
	}
	if len(entries) > AuditRingSize {
		// One report cannot flood the log: only the newest AuditRingSize hits would survive in the ring anyway.
		s.a.Log.Warn("audit log report truncated", "node_id", r.P.ID, "entries", len(entries), "kept", AuditRingSize)
		entries = entries[len(entries)-AuditRingSize:]
	}
	ids := make([]uint64, len(entries))
	for i, e := range entries {
		ids[i] = e.UserID
	}
	served, err := s.Served(ctx, r, ids)
	if err != nil {
		return err
	}
	entries = slices.DeleteFunc(entries, func(e AuditEntry) bool { return !served[e.UserID] })
	routes, err := s.Routes(ctx, r.P.RouteIDs)
	if err != nil {
		return err
	}
	rules := map[uint64]string{}
	for _, rule := range RenderAuditRules(routes) {
		rules[rule.ID] = rule.Rule
	}
	ring, now := s.ring(), time.Now()
	for _, e := range entries {
		h := AuditHit{At: now, NodeID: r.P.ID, UserID: e.UserID, AuditID: e.AuditID, RouteID: e.AuditID / 1000, Rule: rules[e.AuditID]}
		s.a.Log.Warn("audit rule hit", "node_id", h.NodeID, "user_id", h.UserID, "route_id", h.RouteID, "rule", h.Rule)
		ring.add(h)
	}
	return nil
}

// AuditHits returns the in-memory audit hits of node nodeID (0 = all nodes), newest first.
func (s *Service) AuditHits(nodeID uint64) []AuditHit {
	all := s.ring().snapshot()
	if nodeID == 0 {
		return all
	}
	out := []AuditHit{}
	for _, h := range all {
		if h.NodeID == nodeID {
			out = append(out, h)
		}
	}
	return out
}

// OnlineUser is a user currently online on a node (docs/NODE_PROTOCOLS.md §5.1).
type OnlineUser struct {
	UserID uint64   `json:"user_id"`
	Email  string   `json:"email"`
	IPs    []string `json:"ips"`
}

// OnlineUsers returns the users online on node id (pass EffectiveID for children) with their emails and live
// IPs, by user id. It is the list behind StatusView.Online.
func (s *Service) OnlineUsers(ctx context.Context, id uint64) ([]OnlineUser, error) {
	return s.OnlineUsersWithDB(ctx, s.a.DB, id)
}

// OnlineUsersWithDB keeps the email snapshot in a caller's authorization transaction.
func (s *Service) OnlineUsersWithDB(ctx context.Context, db *gorm.DB, id uint64) ([]OnlineUser, error) {
	alive := s.a.Online.NodeOnline(id, s.Window())
	out := make([]OnlineUser, 0, len(alive))
	if len(alive) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(alive))
	for uid := range alive {
		ids = append(ids, uid)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	emails := make(map[uint64]string, len(ids))
	// Chunked: SQLite allows at most 32766 bound parameters per statement (PostgreSQL/MySQL 65535).
	const chunk = 1000
	for i := 0; i < len(ids); i += chunk {
		var rows []struct {
			ID    uint64
			Email string
		}
		part := ids[i:min(i+chunk, len(ids))]
		if err := db.WithContext(ctx).Model(&model.User{}).Select("id", "email").Where("id IN ?", part).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			emails[r.ID] = r.Email
		}
	}
	for _, uid := range ids {
		ips := alive[uid]
		sort.Strings(ips)
		out = append(out, OnlineUser{UserID: uid, Email: emails[uid], IPs: ips})
	}
	return out, nil
}
