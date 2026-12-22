// Package settings is the typed, cached key/value settings service backed by the settings table.
// Values are JSON-encoded in the database; reads come from an in-memory snapshot that is replaced atomically
// after every successful Set, so reads never touch the database.
package settings

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/mail"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/linusxiong/ggboard/internal/model"
)

// Service reads and writes settings.
type Service struct {
	db   *gorm.DB
	mu   sync.Mutex // serializes writers
	snap atomic.Pointer[snapshot]
}

// snapshot is one immutable set of values. The version is part of it, so a reader that takes the version first and the
// values after it never labels old values with a new version.
type snapshot struct {
	vals    map[string]any
	version uint64
}

// FieldErrors maps setting keys to validation messages. It implements error and is rendered by httpx.Fail
// as a 400 validation_failed response.
type FieldErrors map[string][]string

func (e FieldErrors) Error() string {
	keys := slices.Sorted(maps.Keys(e))
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+strings.Join(e[k], ", "))
	}
	return "settings: invalid values: " + strings.Join(parts, "; ")
}

// FieldErrors returns the per-field messages.
func (e FieldErrors) FieldErrors() map[string][]string { return e }

// generated lists the secrets created on first boot (32 random characters) and regenerated when reset to null.
var generated = []string{"server_token", "telegram_webhook_secret"}

// New loads all settings and generates server_token and telegram_webhook_secret on first boot.
func New(db *gorm.DB) (*Service, error) {
	s := &Service{db: db}
	if err := addEvents(db); err != nil {
		return nil, err
	}
	if err := s.Reload(context.Background()); err != nil {
		return nil, err
	}
	for _, key := range generated {
		if s.String(key) == "" {
			if err := s.Set(map[string]any{key: RandomToken(32)}); err != nil {
				return nil, fmt.Errorf("settings: generate %s: %w", key, err)
			}
		}
	}
	return s, nil
}

// Reload re-reads every row from the database.
func (s *Service) Reload(ctx context.Context) error {
	var rows []model.Setting
	if err := s.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return fmt.Errorf("settings: load: %w", err)
	}
	vals := maps.Clone(Defaults)
	for _, r := range rows {
		var raw any
		if err := json.Unmarshal([]byte(r.Value), &raw); err != nil {
			continue // corrupt row: keep default
		}
		if d, ok := defIndex[r.Key]; ok {
			v, err := normalize(d, raw)
			if err != nil {
				continue
			}
			vals[r.Key] = v
		} else {
			vals[r.Key] = raw
		}
	}
	for {
		old := s.snap.Load()
		next := &snapshot{vals: vals, version: 1}
		if old != nil {
			next.version = old.version + 1
		}
		if s.snap.CompareAndSwap(old, next) {
			return nil
		}
	}
}

func (s *Service) snapshot() map[string]any {
	if p := s.snap.Load(); p != nil {
		return p.vals
	}
	return Defaults
}

// Version changes whenever the values are replaced (a save or a reload). To cache something derived from settings, read
// the version first, then the values, and keep the result until Version differs.
func (s *Service) Version() uint64 {
	if p := s.snap.Load(); p != nil {
		return p.version
	}
	return 0
}

// Get returns the current value of key (its default when unset; nil for unknown keys).
// Slices and maps are shared: do not mutate them (String/Strings/JSON return copies).
func (s *Service) Get(key string) any { return s.snapshot()[key] }

// String returns a string setting ("" if missing or not a string).
func (s *Service) String(key string) string {
	v, _ := s.Get(key).(string)
	return v
}

// Int returns an int setting (0 if missing).
func (s *Service) Int(key string) int {
	switch v := s.Get(key).(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

// Int64 returns an int setting as int64.
func (s *Service) Int64(key string) int64 { return int64(s.Int(key)) }

// Bool returns a bool setting.
func (s *Service) Bool(key string) bool {
	v, _ := s.Get(key).(bool)
	return v
}

// Strings returns a copy of a []string setting (never nil).
func (s *Service) Strings(key string) []string {
	v, _ := s.Get(key).([]string)
	return append([]string{}, v...)
}

// JSON decodes a setting (typically TypeJSON) into dst.
func (s *Service) JSON(key string, dst any) error {
	b, err := json.Marshal(s.Get(key))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

// Duration returns an int setting multiplied by unit (e.g. Duration("server_push_interval", time.Second)).
func (s *Service) Duration(key string, unit time.Duration) time.Duration {
	return time.Duration(s.Int(key)) * unit
}

// All returns a copy of every setting (including secrets and hidden keys).
func (s *Service) All() map[string]any { return maps.Clone(s.snapshot()) }

// AllGrouped returns {group: {key: value}} for every visible key, secrets included (admin only).
func (s *Service) AllGrouped() map[string]map[string]any {
	vals := s.snapshot()
	out := make(map[string]map[string]any, len(groupOrder))
	for _, d := range defs {
		if d.Hidden {
			continue
		}
		if out[d.Group] == nil {
			out[d.Group] = map[string]any{}
		}
		out[d.Group][d.Key] = vals[d.Key]
	}
	return out
}

// Set validates and persists values (key -> value). A nil value resets the key to its default. Unknown keys
// and invalid values are rejected as FieldErrors without writing anything.
func (s *Service) Set(values map[string]any) error {
	return s.SetContext(context.Background(), values)
}

// SetContext is Set with a context.
func (s *Service) SetContext(ctx context.Context, values map[string]any) error {
	return s.SetContextIf(ctx, values, nil)
}

// SetContextIf saves values only when authorize succeeds inside the write transaction.
func (s *Service) SetContextIf(ctx context.Context, values map[string]any, authorize func(*gorm.DB) error) error {
	if len(values) == 0 && authorize == nil {
		return nil
	}
	for _, key := range generated {
		if v, ok := values[key]; ok && v == nil {
			// "Reset to default" means a fresh token, as on first boot: the default ("") would disconnect every node
			// (an unset token rejects all requests) or the Telegram webhook until the next restart regenerated it.
			values = maps.Clone(values)
			values[key] = RandomToken(32)
		}
	}
	errs := FieldErrors{}
	type write struct {
		key   string
		value string
		reset bool
	}
	writes := make([]write, 0, len(values))
	next := make(map[string]any, len(values)) // the values the save leaves, for crossCheck
	keys := slices.Sorted(maps.Keys(values))
	for _, k := range keys {
		d, ok := defIndex[k]
		if !ok {
			errs[k] = append(errs[k], "unknown setting")
			continue
		}
		if values[k] == nil {
			writes = append(writes, write{key: k, reset: true})
			next[k] = Defaults[k]
			continue
		}
		v, err := normalize(d, values[k])
		if err != nil {
			var nested FieldErrors // messages on parts of the value, by path
			if errors.As(err, &nested) {
				for path, msgs := range nested {
					errs[k+"."+path] = append(errs[k+"."+path], msgs...)
				}
				continue
			}
			errs[k] = append(errs[k], err.Error())
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			errs[k] = append(errs[k], "cannot encode value")
			continue
		}
		writes = append(writes, write{key: k, value: string(b)})
		next[k] = v
	}
	if len(errs) > 0 {
		return errs
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if errs := crossCheck(s.snapshot(), next); len(errs) > 0 {
		return errs
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if authorize != nil {
			if err := authorize(tx); err != nil {
				return err
			}
		}
		now := time.Now()
		if err := claimAssets(tx, next, now); err != nil {
			return err
		}
		for _, w := range writes {
			if w.reset {
				if err := tx.Delete(&model.Setting{Key: w.key}).Error; err != nil {
					return err
				}
				continue
			}
			row := model.Setting{Key: w.key, Value: w.value, UpdatedAt: now}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
			}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("settings: save: %w", err)
	}
	return s.Reload(ctx)
}

// commissionLevels are the three commission_distribution shares, each a percentage of one order's commission.
var commissionLevels = []string{"commission_distribution_l1", "commission_distribution_l2", "commission_distribution_l3"}

// crossCheck validates the rules between settings on the values a save leaves (cur overlaid with next, read under
// s.mu so concurrent saves cannot combine into a violation). A rule is checked only when the save touches one of its
// keys, so a stored violation (imported, or saved before the rule) does not block unrelated saves; the messages go
// to the touched keys. Rules: commission_distribution_l1 + _l2 + _l3 ≤ 100, as more would pay out more than the
// order's commission; tickets by e-mail need their address (without a +tag, which carries the ticket of a reply),
// the Resend API key and the webhook signing secret (the messages go to the missing keys).
func crossCheck(cur, next map[string]any) FieldErrors {
	get := func(k string) any {
		if v, ok := next[k]; ok {
			return v
		}
		return cur[k]
	}
	errs := FieldErrors{}
	sum, touched := 0, false
	for _, k := range commissionLevels {
		n, _ := get(k).(int)
		sum += n
		_, in := next[k]
		touched = touched || in
	}
	if touched && sum > 100 {
		for _, k := range commissionLevels {
			if _, in := next[k]; in {
				errs[k] = append(errs[k], "the three commission levels add up to more than 100%")
			}
		}
	}
	checkEmailTickets(get, next, errs)
	return errs
}

// emailTicketKeys are the settings of tickets by e-mail.
var emailTicketKeys = []string{"email_ticket_enable", "email_ticket_address", "resend_api_key", "resend_webhook_secret"}

func checkEmailTickets(get func(string) any, next map[string]any, errs FieldErrors) {
	touched := false
	for _, k := range emailTicketKeys {
		_, in := next[k]
		touched = touched || in
	}
	if !touched {
		return
	}
	str := func(k string) string { v, _ := get(k).(string); return strings.TrimSpace(v) }
	if local, _, _ := strings.Cut(str("email_ticket_address"), "@"); strings.Contains(local, "+") {
		errs["email_ticket_address"] = append(errs["email_ticket_address"], "must not contain a +tag")
	}
	if on, _ := get("email_ticket_enable").(bool); !on {
		return
	}
	// The webhook secret may follow: POST /admin/settings/resend/webhook needs the key saved and fills it in, and
	// tickets by e-mail stay off until it is set (ticket.EmailEnabled).
	for _, k := range emailTicketKeys[1:3] {
		if str(k) == "" {
			errs[k] = append(errs[k], "is required for tickets by e-mail")
		}
	}
	if sec := str("resend_webhook_secret"); sec != "" && !strings.HasPrefix(sec, "whsec_") {
		errs["resend_webhook_secret"] = append(errs["resend_webhook_secret"], "must be the whsec_ signing secret of the Resend webhook")
	}
}

var errType = errors.New("invalid type")

// normalize converts a decoded JSON (or Go) value to the canonical Go type of d and validates it.
func normalize(d Def, v any) (any, error) {
	if d.check != nil {
		return d.check(v)
	}
	switch d.Type {
	case TypeString:
		str, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("must be a string")
		}
		if len(d.Options) > 0 && !slices.Contains(d.Options, str) {
			return nil, fmt.Errorf("must be one of: %s", strings.Join(d.Options, ", "))
		}
		if d.MinLen != nil && str != "" && len(str) < *d.MinLen {
			return nil, fmt.Errorf("must be at least %d characters", *d.MinLen)
		}
		if d.URL {
			u, ok := NormalizeURL(str)
			if !ok {
				return nil, fmt.Errorf("must be an http(s) URL")
			}
			str = u
		}
		if d.Image {
			u, ok := normalizeImage(str)
			if !ok {
				return nil, fmt.Errorf("must be an http(s) URL or an uploaded image")
			}
			str = u
		}
		if d.MaxLen != nil || d.SingleLine {
			t, msg := cleanText(str, d.SingleLine)
			if msg != "" {
				return nil, errors.New(msg)
			}
			if str = t; d.MaxLen != nil && utf8.RuneCountInString(str) > *d.MaxLen {
				return nil, fmt.Errorf("must be at most %d characters", *d.MaxLen)
			}
		}
		if d.Email {
			str = strings.TrimSpace(str)
			if str != "" && !ValidEmail(str) {
				return nil, fmt.Errorf("must be an e-mail address")
			}
		}
		return str, nil
	case TypeInt:
		n, err := toInt(v)
		if err != nil {
			return nil, fmt.Errorf("must be an integer")
		}
		if d.Min != nil && n < *d.Min {
			return nil, fmt.Errorf("must be at least %d", *d.Min)
		}
		if d.Max != nil && n > *d.Max {
			return nil, fmt.Errorf("must be at most %d", *d.Max)
		}
		return n, nil
	case TypeBool:
		switch x := v.(type) {
		case bool:
			return x, nil
		case float64:
			return x != 0, nil
		case int:
			return x != 0, nil
		case string:
			bv, err := strconv.ParseBool(strings.TrimSpace(x))
			if err != nil {
				return nil, fmt.Errorf("must be a boolean")
			}
			return bv, nil
		}
		return nil, fmt.Errorf("must be a boolean")
	case TypeStrings:
		out := []string{}
		switch x := v.(type) {
		case []string:
			for _, e := range x {
				if e = strings.TrimSpace(e); e != "" {
					out = append(out, e)
				}
			}
		case []any:
			for _, e := range x {
				str, ok := e.(string)
				if !ok {
					return nil, fmt.Errorf("must be a list of strings")
				}
				if str = strings.TrimSpace(str); str != "" {
					out = append(out, str)
				}
			}
		case string:
			for _, e := range strings.FieldsFunc(x, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
				if e = strings.TrimSpace(e); e != "" {
					out = append(out, e)
				}
			}
		default:
			return nil, fmt.Errorf("must be a list of strings")
		}
		if len(d.Options) > 0 {
			for _, e := range out {
				if !slices.Contains(d.Options, e) {
					return nil, fmt.Errorf("unknown value %q: must be among %s", e, strings.Join(d.Options, ", "))
				}
			}
		}
		if d.Unique {
			seen := make(map[string]bool, len(out))
			out = slices.DeleteFunc(out, func(e string) bool {
				dup := seen[e]
				seen[e] = true
				return dup
			})
		}
		return out, nil
	case TypeJSON:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("must be valid JSON")
		}
		var out any
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, fmt.Errorf("must be valid JSON")
		}
		return out, nil
	}
	return nil, errType
}

// ValidEmail reports whether s is a bare e-mail address (user@domain, no display name or comments).
func ValidEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Name == "" && a.Address == s && len(s) <= 254 && strings.Contains(s[strings.LastIndexByte(s, '@')+1:], ".")
}

// maxURLLen bounds URL settings.
const maxURLLen = 2048

// NormalizeURL is the check of URL settings (withURL): s trimmed, "" allowed, otherwise an absolute http(s) URL
// with a host and no credentials. A value without a scheme gets https:// ("panel.example.com", the way passkeys
// already read app_url), so such values stored before these keys were checked keep working. ok is false for
// anything else: relative paths, javascript:, mailto:, tg: and other schemes.
func NormalizeURL(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	if !strings.Contains(s, "://") {
		if withScheme := "https://" + s; validHTTPURL(withScheme) {
			return withScheme, true
		}
		return s, false
	}
	return s, validHTTPURL(s)
}

// validHTTPURL reports whether s is an absolute http or https URL with a host, without credentials, spaces or
// control characters.
func validHTTPURL(s string) bool {
	if len(s) > maxURLLen || strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.Opaque != "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return scheme == "http" || scheme == "https"
}

func toInt(v any) (int, error) {
	switch x := v.(type) {
	case int:
		return x, nil
	case int64:
		return int(x), nil
	case int32:
		return int(x), nil
	case float64:
		if x != math.Trunc(x) || math.IsInf(x, 0) || math.IsNaN(x) {
			return 0, errType
		}
		return int(x), nil
	case json.Number:
		n, err := x.Int64()
		return int(n), err
	case string:
		return strconv.Atoi(strings.TrimSpace(x))
	}
	return 0, errType
}

const alnum = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// RandomToken returns n cryptographically random alphanumeric characters.
func RandomToken(n int) string {
	out := make([]byte, n)
	buf := make([]byte, n*2)
	for filled := 0; filled < n; {
		if _, err := rand.Read(buf); err != nil {
			panic("settings: crypto/rand failed: " + err.Error())
		}
		for _, c := range buf {
			if c >= 248 { // 248 = 62*4: reject to avoid modulo bias
				continue
			}
			out[filled] = alnum[int(c)%len(alnum)]
			filled++
			if filled == n {
				break
			}
		}
	}
	return string(out)
}

// SortedKeys returns every known key sorted (useful for docs/tests).
func SortedKeys() []string {
	keys := make([]string, 0, len(defs))
	for _, d := range defs {
		keys = append(keys, d.Key)
	}
	sort.Strings(keys)
	return keys
}
