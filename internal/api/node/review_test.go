package node_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/model"
	nodesvc "github.com/linusxiong/ggboard/internal/service/node"
)

// Review 2026-10-22: a uid ≥ 2^63 cannot be bound by database/sql; before the fix it was buffered, failed the
// flush transaction, was restored and failed every later flush, so nobody's traffic was ever recorded.
func TestReviewPushHugeUIDDoesNotPoisonFlush(t *testing.T) {
	e := newEnv(t)
	g := e.group("g")
	n := e.node(model.Node{Type: "vmess", Host: "v.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, ProtocolSettings: model.JSONMap{}})
	u := e.user("huge@example.com", uuid1, g, nil, nil)

	body := fmt.Sprintf(`{"9223372036854775808":[1,1],"18446744073709551615":[1,1],"424242":[5,5],"%d":[10,20]}`, u.ID)
	rec := e.do(http.MethodPost, uniURL("push", n.ID, "vmess"), body, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("push = %d %s", rec.Code, rec.Body.String())
	}
	e.flush()
	e.flush() // nothing restored
	if p := e.a.Traffic.Pending(); p != 0 {
		t.Fatalf("pending after flush = %d", p)
	}
	var got model.User
	if err := e.a.DB.First(&got, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.U != 10 || got.D != 20 {
		t.Fatalf("u/d = %d/%d", got.U, got.D)
	}
	var rows int64
	e.a.DB.Model(&model.StatUser{}).Count(&rows)
	if rows != 1 {
		t.Fatalf("stat_users rows = %d, want 1 (unknown uids are ignored)", rows)
	}

	// soga NODE-ID beyond int64 is a bad id (400), never a 500.
	h := sogaHeaders(0, "vmess")
	h["NODE-ID"] = "9223372036854775808"
	if rec := e.do(http.MethodGet, "/api/v1/node", nil, h); rec.Code != http.StatusBadRequest {
		t.Fatalf("huge NODE-ID = %d %s", rec.Code, rec.Body.String())
	}
}

// Review 2026-10-22: counters above MaxReportCount are dropped instead of overflowing users.u.
func TestReviewPushRejectsAbsurdCounters(t *testing.T) {
	e := newEnv(t)
	g := e.group("g")
	n := e.node(model.Node{Type: "vmess", Host: "v.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, ProtocolSettings: model.JSONMap{}})
	u := e.user("big@example.com", uuid1, g, nil, nil)
	for range 2 {
		body := fmt.Sprintf(`{"%d":[9223372036854775807,0]}`, u.ID)
		if rec := e.do(http.MethodPost, uniURL("push", n.ID, "vmess"), body, nil); rec.Code != http.StatusOK {
			t.Fatalf("push = %d", rec.Code)
		}
	}
	e.flush()
	var got model.User
	if err := e.a.DB.First(&got, u.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.U != 0 {
		t.Fatalf("u = %d, want 0 (absurd counter dropped)", got.U)
	}
}

// Review 2026-10-22: alive reports are bounded per user (count and address length).
func TestReviewAliveBounded(t *testing.T) {
	e := newEnv(t)
	g := e.group("g")
	n := e.node(model.Node{Type: "vmess", Host: "v.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, ProtocolSettings: model.JSONMap{}})
	u := e.user("alive@example.com", uuid1, g, nil, nil)
	ips := make([]string, 0, 1000)
	for i := range 1000 {
		ips = append(ips, fmt.Sprintf(`"10.%d.%d.1"`, i/256, i%256))
	}
	ips = append(ips, `"`+strings.Repeat("a", 10000)+`"`)
	body := fmt.Sprintf(`{"%d":[%s]}`, u.ID, strings.Join(ips, ","))
	if rec := e.do(http.MethodPost, uniURL("alive", n.ID, "vmess"), body, nil); rec.Code != http.StatusOK {
		t.Fatalf("alive = %d %s", rec.Code, rec.Body.String())
	}
	got := e.a.Online.AliveIPs(u.ID)
	if len(got) != nodesvc.MaxAliveIPsPerUser {
		t.Fatalf("alive ips = %d, want %d", len(got), nodesvc.MaxAliveIPsPerUser)
	}
	for _, ip := range got {
		if len(ip) > nodesvc.MaxAliveIPLen {
			t.Fatalf("oversized ip kept: %d bytes", len(ip))
		}
	}
}

// Review 2026-10-22: a request that resolved P before an admin write must not cache a body rendered from the
// old P under the new cache generation.
func TestReviewNodeBodyNotStaleAfterWrite(t *testing.T) {
	e := newEnv(t)
	g := e.group("g")
	n := e.node(model.Node{Type: "vmess", Host: "v.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, ProtocolSettings: model.JSONMap{}})
	svc := nodesvc.New(e.a)
	ctx := context.Background()
	r1, err := svc.Resolve(ctx, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Admin write between Resolve and rendering.
	if err := e.a.DB.Model(&model.Node{}).Where("id = ?", n.ID).Updates(map[string]any{"server_port": 8443, "updated_at": time.Now().Add(time.Second)}).Error; err != nil {
		t.Fatal(err)
	}
	svc.Invalidate()
	if _, err := svc.UniProxyConfig(ctx, r1); err != nil { // in-flight request renders the old P
		t.Fatal(err)
	}
	r2, err := svc.Resolve(ctx, n.ID)
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.UniProxyConfig(ctx, r2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b.JSON), "8443") {
		t.Fatalf("stale config served after write: %s", b.JSON)
	}
}

// Review 2026-10-22: node endpoints had no limit at all, so server_token could be guessed online. Failed checks
// are now limited per client address (429 once exhausted). Security audit 2026-10-22 §9: the exhausted address used
// to be refused without comparing the token, so anyone sharing it with the backends could stop node sync; the token
// is now compared first and the right one is never limited.
func TestReviewNodeTokenFailuresLimited(t *testing.T) {
	e := newEnv(t)
	g := e.group("g")
	n := e.node(model.Node{Type: "vmess", Host: "v.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, ProtocolSettings: model.JSONMap{}})
	bad := fmt.Sprintf("/api/v1/server/UniProxy/config?node_id=%d&node_type=vmess&token=wrong", n.ID)
	codes := map[int]int{}
	for range 31 {
		codes[e.do(http.MethodGet, bad, nil, nil).Code]++
	}
	if codes[http.StatusForbidden] != 30 || codes[http.StatusTooManyRequests] != 1 {
		t.Fatalf("codes = %v", codes)
	}
	h := sogaHeaders(n.ID, "vmess")
	if rec := e.do(http.MethodGet, "/soga/api/v1/node", nil, h); rec.Code != http.StatusOK {
		t.Fatalf("exhausted address with the right key = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec := e.do(http.MethodGet, uniURL("config", n.ID, "vmess"), nil, nil); rec.Code != http.StatusOK {
		t.Fatalf("exhausted address with the right token = %d %s, want 200", rec.Code, rec.Body.String())
	}
	h["API-KEY"] = "wrong"
	if rec := e.do(http.MethodGet, "/soga/api/v1/node", nil, h); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("exhausted address with a wrong key = %d, want 429", rec.Code)
	}
}

// Security audit 2026-10-22 §9: the failure bucket is keyed by client IP only (the port does not count, IPv6 by
// /64), and a backend sharing an exhausted address with an attacker keeps working.
func TestAuditNodeTokenLimiterKeyAndValidToken(t *testing.T) {
	e := newEnv(t)
	g := e.group("g")
	n := e.node(model.Node{Type: "vmess", Host: "v.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, ProtocolSettings: model.JSONMap{}})
	from := func(remote, key string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/node", nil)
		req.RemoteAddr = remote
		for k, v := range sogaHeaders(n.ID, "vmess") {
			req.Header.Set(k, v)
		}
		req.Header.Set("API-KEY", key)
		rec := httptest.NewRecorder()
		e.r.ServeHTTP(rec, req)
		return rec.Code
	}
	for i := range 30 {
		if code := from(fmt.Sprintf("192.0.2.10:%d", 40000+i), "wrong"); code != http.StatusForbidden {
			t.Fatalf("failure %d = %d, want 403", i+1, code)
		}
	}
	if code := from("192.0.2.10:50001", "wrong"); code != http.StatusTooManyRequests {
		t.Fatalf("new port, same IP = %d, want 429 (the port is not part of the key)", code)
	}
	if code := from("192.0.2.10:50002", testToken); code != http.StatusOK {
		t.Fatalf("backend on the exhausted IP = %d, want 200", code)
	}
	if code := from("198.51.100.7:40000", "wrong"); code != http.StatusForbidden {
		t.Fatalf("other IP = %d, want 403 (own bucket)", code)
	}

	for i := range 30 {
		if code := from(fmt.Sprintf("[2001:db8:1:2::%x]:443", i+1), "wrong"); code != http.StatusForbidden {
			t.Fatalf("IPv6 failure %d = %d, want 403", i+1, code)
		}
	}
	if code := from("[2001:db8:1:2:ffff::1]:443", "wrong"); code != http.StatusTooManyRequests {
		t.Fatalf("same IPv6 /64 = %d, want 429", code)
	}
	if code := from("[2001:db8:1:2:ffff::2]:443", testToken); code != http.StatusOK {
		t.Fatalf("backend in the exhausted /64 = %d, want 200", code)
	}
}

// Every 429 carries Retry-After (docs/API.md, Conventions); the node 429s had none. Both protocols now set it from the
// failure bucket as httpx.Limiter.Deny does (seconds until the address may fail again; the bucket refills one failure
// a minute) and keep their own 429 bodies, for a wrong token (first check) and for another node's token (second
// check). The right token from the exhausted address still gets its 200 and 304, without Retry-After.
func TestNodeTokenLimitRetryAfter(t *testing.T) {
	e := newEnv(t)
	g := e.group("g")
	n := e.node(model.Node{Type: "vmess", Host: "v.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, ProtocolSettings: model.JSONMap{}})
	e.node(model.Node{Type: "vmess", Host: "o.example.com", ServerPort: 443, Rate: 1, GroupIDs: model.JSONSlice[uint64]{g}, Token: nodeAToken, ProtocolSettings: model.JSONMap{}})
	send := func(remote string, soga bool, key, ifNoneMatch string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, uniURLWith("config", n.ID, "vmess", key), nil)
		if soga {
			req = httptest.NewRequest(http.MethodGet, "/soga/api/v1/node", nil)
			for k, v := range sogaHeadersWith(n.ID, "vmess", key) {
				req.Header.Set(k, v)
			}
		}
		req.RemoteAddr = remote
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		e.r.ServeHTTP(rec, req)
		return rec
	}
	const (
		uniDenied   = `{"code":"forbidden","message":"invalid token"}`
		uniLimited  = `{"code":"rate_limited","message":"too many invalid tokens, retry later"}`
		sogaDenied  = `{"code":403,"message":"invalid API-KEY"}`
		sogaLimited = `{"code":429,"message":"too many invalid API-KEY attempts, retry later"}`
	)
	for i, tc := range []struct {
		name            string
		soga            bool
		key             string
		denied, limited string
	}{
		{"uniproxy, wrong token", false, "wrong", uniDenied, uniLimited},
		{"uniproxy, another node's token", false, nodeAToken, uniDenied, uniLimited},
		{"soga, wrong key", true, "wrong", sogaDenied, sogaLimited},
		{"soga, another node's key", true, nodeAToken, sogaDenied, sogaLimited},
	} {
		remote := fmt.Sprintf("192.0.2.%d:40000", 20+i) // a bucket of its own
		for j := range 30 {
			if rec := send(remote, tc.soga, tc.key, ""); rec.Code != http.StatusForbidden || rec.Body.String() != tc.denied || rec.Header().Get("Retry-After") != "" {
				t.Fatalf("%s: failure %d = %d %s (Retry-After %q)", tc.name, j+1, rec.Code, rec.Body.String(), rec.Header().Get("Retry-After"))
			}
		}
		rec := send(remote, tc.soga, tc.key, "")
		ra := rec.Header().Get("Retry-After")
		if secs, err := strconv.Atoi(ra); rec.Code != http.StatusTooManyRequests || rec.Body.String() != tc.limited || err != nil || secs < 1 || secs > 60 {
			t.Fatalf("%s: limited = %d %s (Retry-After %q, want 1..60)", tc.name, rec.Code, rec.Body.String(), ra)
		}
		ok := send(remote, tc.soga, testToken, "")
		tag := ok.Header().Get("ETag")
		if ok.Code != http.StatusOK || tag == "" || ok.Header().Get("Retry-After") != "" {
			t.Fatalf("%s: right token from the exhausted address = %d, ETag %q, Retry-After %q", tc.name, ok.Code, tag, ok.Header().Get("Retry-After"))
		}
		if rec := send(remote, tc.soga, testToken, tag); rec.Code != http.StatusNotModified || rec.Header().Get("Retry-After") != "" {
			t.Fatalf("%s: If-None-Match = %d, Retry-After %q, want 304 without it", tc.name, rec.Code, rec.Header().Get("Retry-After"))
		}
	}
}

// Review 2026-10-22: the admin "online users" view bound every alive uid in one IN list; above 32766 SQLite (65535
// PostgreSQL/MySQL) parameters the query failed and the page answered 500.
func TestReviewOnlineUsersChunked(t *testing.T) {
	e := newEnv(t)
	u := e.user("online@example.com", uuid1, e.group("g"), nil, nil)
	const n = 33000
	alive := make(map[uint64][]string, n)
	for i := range uint64(n) {
		alive[1_000_000+i] = []string{"10.0.0.1"}
	}
	alive[u.ID] = []string{"10.0.0.2"}
	e.a.Online.SetNodeAlive(7, alive)
	got, err := nodesvc.New(e.a).OnlineUsers(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != n+1 || got[0].UserID != u.ID || got[0].Email != u.Email {
		t.Fatalf("online users = %d, first %+v", len(got), got[0])
	}
}
