package update_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/notify"
	"github.com/linusxiong/ggboard/internal/notify/notifytest"
	"github.com/linusxiong/ggboard/internal/service/update"
	"github.com/linusxiong/ggboard/internal/testutil"
)

const latestPath = "/repos/linusxiong/ggboard/releases/latest"

// fakeGitHub answers GET /repos/linusxiong/ggboard/releases/latest with the configured release, revalidating
// If-None-Match against its ETag like GitHub does.
type fakeGitHub struct {
	*httptest.Server
	mu       sync.Mutex
	status   int
	body     string
	etag     string
	header   http.Header
	delay    time.Duration
	chunked  bool
	requests []http.Header
	paths    []string
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{status: http.StatusNotFound}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Header.Clone())
		f.paths = append(f.paths, r.URL.Path)
		status, body, etag, header, delay, chunked := f.status, f.body, f.etag, f.header, f.delay, f.chunked
		f.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		for k, v := range header {
			w.Header()[k] = v
		}
		if etag != "" {
			w.Header().Set("ETag", etag)
			if status == http.StatusOK && r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if !chunked {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		}
		w.WriteHeader(status)
		if chunked {
			w.(http.Flusher).Flush()
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(f.Close)
	return f
}

// answer sets the next answers: status, body and ETag ("" = none).
func (f *fakeGitHub) answer(status int, body, etag string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body, f.etag, f.header = status, body, etag, nil
}

func (f *fakeGitHub) set(fn func(f *fakeGitHub)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeGitHub) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeGitHub) last(t *testing.T) http.Header {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("no request")
	}
	return f.requests[len(f.requests)-1]
}

// release is a GitHub release object (the fields we read, plus some we ignore).
func release(tag, notes string) string {
	b, _ := json.Marshal(map[string]any{
		"url":          "https://api.github.com/repos/linusxiong/ggboard/releases/1",
		"html_url":     "https://github.com/linusxiong/ggboard/releases/tag/" + tag,
		"tag_name":     tag,
		"name":         tag,
		"draft":        false,
		"prerelease":   false,
		"published_at": "2026-12-20T08:00:00Z",
		"body":         notes,
		"assets":       []any{},
	})
	return string(b)
}

func newEnv(t *testing.T, version string, opts ...testutil.Option) (*app.App, *fakeGitHub, *update.Service) {
	t.Helper()
	a := testutil.NewTestApp(t, opts...)
	a.Version = version
	f := newFakeGitHub(t)
	s := update.Of(a)
	s.SetEndpoint(f.URL, f.Client())
	return a, f, s
}

func TestCheckStoresTheLatestReleaseAndRevalidates(t *testing.T) {
	a, f, s := newEnv(t, "v1.2.3-4-gabc1234-dirty")
	f.answer(http.StatusOK, release("v1.2.4", "### Fixed\n- a\n\n### Security\n- b"), `W/"etag-1"`)
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	h := f.last(t)
	if f.paths[0] != latestPath || h.Get("User-Agent") != "ggboard" || h.Get("If-None-Match") != "" ||
		h.Get("Authorization") != "" || h.Get("Accept") != "application/vnd.github+json" {
		t.Fatalf("request %s %v", f.paths[0], h)
	}
	st := update.Load(a)
	l := st.Latest
	if l == nil || l.Version != "1.2.4" || l.Tag != "v1.2.4" || l.URL != "https://github.com/linusxiong/ggboard/releases/tag/v1.2.4" ||
		!l.Security || l.PublishedAt == nil || !l.PublishedAt.Equal(time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)) ||
		st.ETag != `W/"etag-1"` || st.CheckedAt == nil || st.Error != "" {
		t.Fatalf("state = %+v latest = %+v", st, l)
	}
	status := update.StatusOf(a)
	if !status.Enabled || status.Current != "v1.2.3-4-gabc1234-dirty" || status.CurrentBase == nil || *status.CurrentBase != "1.2.3" ||
		!status.Available || status.Latest == nil || status.CheckedAt == nil || status.Error != "" {
		t.Fatalf("status = %+v", status)
	}

	// The next check sends the ETag; GitHub's 304 keeps the release and counts as an answer.
	first := *st.CheckedAt
	time.Sleep(5 * time.Millisecond)
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Get("If-None-Match"); got != `W/"etag-1"` {
		t.Fatalf("If-None-Match = %q", got)
	}
	st = update.Load(a)
	if st.Latest == nil || st.Latest.Version != "1.2.4" || st.ETag != `W/"etag-1"` || st.CheckedAt == nil || !st.CheckedAt.After(first) {
		t.Fatalf("after 304: %+v", st)
	}

	// A new release (new ETag) replaces it.
	f.answer(http.StatusOK, release("v1.3.0", "### Added\n- c"), `W/"etag-2"`)
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st = update.Load(a); st.Latest.Version != "1.3.0" || st.Latest.Security || st.ETag != `W/"etag-2"` {
		t.Fatalf("after new release: %+v", st)
	}
}

func TestCheckWithoutAnyRelease(t *testing.T) {
	a, f, s := newEnv(t, "v1.2.3")
	f.answer(http.StatusNotFound, `{"message":"Not Found"}`, "")
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	st := update.StatusOf(a)
	if st.Latest != nil || st.Available || st.CheckedAt == nil || st.Error != "" {
		t.Fatalf("status = %+v", st)
	}

	// A repository whose releases were all removed: the stored one goes too.
	f.answer(http.StatusOK, release("v1.2.4", ""), `"e"`)
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.answer(http.StatusNotFound, `{"message":"Not Found"}`, "")
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := update.Load(a); st.Latest != nil || st.ETag != "" || st.Error != "" {
		t.Fatalf("state = %+v", st)
	}
}

func TestFailedChecksKeepTheLastKnownRelease(t *testing.T) {
	update.SetTunables(t, 200*time.Millisecond, 1<<20, time.Hour)
	a, f, s := newEnv(t, "v1.2.3")
	f.answer(http.StatusOK, release("v1.2.4", ""), `"e1"`)
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	checked := *update.Load(a).CheckedAt

	expectFailure := func(want string) {
		t.Helper()
		err := s.Check(t.Context())
		var ce *update.CheckError
		if !errors.As(err, &ce) || err.Error() != want {
			t.Fatalf("err = %v, want %q", err, want)
		}
		st := update.Load(a)
		if st.Error != want || st.Latest == nil || st.Latest.Version != "1.2.4" || !st.CheckedAt.Equal(checked) {
			t.Fatalf("state = %+v", st)
		}
		if status := update.StatusOf(a); !status.Available || status.Error != want {
			t.Fatalf("status = %+v", status)
		}
	}
	f.answer(http.StatusServiceUnavailable, `{"message":"busy"}`, "")
	expectFailure("GitHub answered HTTP 503")
	f.set(func(f *fakeGitHub) {
		f.status, f.body, f.etag = http.StatusForbidden, `{"message":"API rate limit exceeded"}`, ""
		f.header = http.Header{"X-Ratelimit-Remaining": {"0"}}
	})
	expectFailure("GitHub rate limit reached; try again later")
	f.answer(http.StatusTooManyRequests, `{}`, "")
	expectFailure("GitHub rate limit reached; try again later")
	f.answer(http.StatusForbidden, `{}`, "")
	expectFailure("GitHub answered HTTP 403")
	f.answer(http.StatusOK, release("v1.2.5", ""), "")
	f.set(func(f *fakeGitHub) { f.delay = 2 * time.Second })
	expectFailure("cannot reach GitHub: timed out")
	f.set(func(f *fakeGitHub) { f.delay = 0 })
	f.Close()
	expectFailure("cannot reach GitHub: connection refused")
}

func TestCheckRejectsWhatIsNotAStableRelease(t *testing.T) {
	a, f, s := newEnv(t, "v1.2.3")
	padded := func(n int) string { // a release whose JSON is exactly n bytes
		base := release("v1.2.4", "")
		return strings.Replace(base, `"body":""`, `"body":"`+strings.Repeat("x", n-len(base))+`"`, 1)
	}
	for _, tc := range []struct {
		name, body, want string
		chunked          bool
	}{
		{"larger than 1 MiB (Content-Length)", padded(1<<20 + 1), "GitHub's answer is larger than 1 MiB", false},
		{"larger than 1 MiB (chunked)", padded(1<<20 + 1), "GitHub's answer is larger than 1 MiB", true},
		{"not JSON", "<html>", "GitHub's answer is not a release", false},
		{"no tag", `{"html_url":"https://github.com/x"}`, "GitHub's answer is not a release", false},
		{"pre-release", strings.Replace(release("v1.3.0-rc.1", ""), `"prerelease":false`, `"prerelease":true`, 1), "the latest release is a draft or a pre-release", false},
		{"draft", strings.Replace(release("v1.3.0", ""), `"draft":false`, `"draft":true`, 1), "the latest release is a draft or a pre-release", false},
		{"tag not a version", release("nightly", ""), "the latest release's tag is not a version", false},
	} {
		f.answer(http.StatusOK, tc.body, "")
		f.set(func(f *fakeGitHub) { f.chunked = tc.chunked })
		if err := s.Check(t.Context()); err == nil || err.Error() != tc.want {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	if st := update.Load(a); st.Latest != nil || st.CheckedAt != nil {
		t.Fatalf("a rejected answer must not be stored: %+v", st)
	}

	// Exactly 1 MiB is fine; a release page that is not an https URL is replaced by the one built from the tag.
	f.answer(http.StatusOK, padded(1<<20), "")
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.answer(http.StatusOK, strings.Replace(release("v1.2.4", ""), `https://github.com/linusxiong/ggboard/releases/tag/v1.2.4`, `javascript:alert(1)`, 1), "")
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if st := update.Load(a); st.Latest == nil || st.Latest.URL != "https://github.com/linusxiong/ggboard/releases/tag/v1.2.4" {
		t.Fatalf("state = %+v", st.Latest)
	}
}

func TestPanelUpdateIsAnnouncedOncePerVersion(t *testing.T) {
	a, f, s := newEnv(t, "v1.2.3")
	rec := notifytest.Attach(t, a)
	f.answer(http.StatusOK, release("v1.2.4", "### 安全\n- x"), `"e1"`)
	for range 3 { // 200, then 304, then 304
		if err := s.Check(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	f.answer(http.StatusOK, release("v1.2.4", "### 安全\n- x"), `"e1b"`) // same version, new ETag
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	evs := rec.Events(t, notify.TypePanelUpdate)
	if len(evs) != 1 {
		t.Fatalf("panel_update events = %d", len(evs))
	}
	if f := notifytest.Fields(evs[0]); f["current"] != "v1.2.3" || f["latest"] != "1.2.4" || f["security"] != "是" ||
		f["release"] != "https://github.com/linusxiong/ggboard/releases/tag/v1.2.4" {
		t.Fatalf("fields = %v", f)
	}
	if st := update.Load(a); st.Notified != "1.2.4" {
		t.Fatalf("notified = %q", st.Notified)
	}

	// The stored state survives a reload from the database (a restart), so the version stays quiet; a newer one is
	// announced.
	if err := a.Settings.Reload(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(t.Context()); err != nil || len(rec.Events(t, notify.TypePanelUpdate)) != 1 {
		t.Fatalf("after reload: err = %v, events = %d", err, len(rec.Events(t, notify.TypePanelUpdate)))
	}
	f.answer(http.StatusOK, release("v1.2.5", ""), `"e2"`)
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	evs = rec.Events(t, notify.TypePanelUpdate)
	if len(evs) != 2 || notifytest.Fields(evs[1])["latest"] != "1.2.5" || notifytest.Fields(evs[1])["security"] != "否" {
		t.Fatalf("events = %+v", evs)
	}
}

func TestNoAnnouncementWhenNotNewer(t *testing.T) {
	for _, version := range []string{"v1.2.4", "v1.2.5-rc.1-3-gabc1234", "dev", "abc1234"} {
		t.Run(version, func(t *testing.T) {
			a, f, s := newEnv(t, version)
			rec := notifytest.Attach(t, a)
			f.answer(http.StatusOK, release("v1.2.4", ""), "")
			if err := s.Check(t.Context()); err != nil {
				t.Fatal(err)
			}
			rec.None(t, notify.TypePanelUpdate)
			st := update.StatusOf(a)
			if st.Available || update.Load(a).Notified != "" || st.Latest == nil {
				t.Fatalf("status = %+v", st)
			}
			if wantBase := version == "v1.2.4" || version == "v1.2.5-rc.1-3-gabc1234"; (st.CurrentBase != nil) != wantBase {
				t.Fatalf("current_base = %v", st.CurrentBase)
			}
		})
	}
}

// Without a notification channel nothing could be delivered: the version is announced once one is set up.
func TestAnnouncedOnceAChannelExists(t *testing.T) {
	a, f, s := newEnv(t, "v1.2.3")
	f.answer(http.StatusOK, release("v1.2.4", ""), "")
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := update.Load(a).Notified; n != "" {
		t.Fatalf("notified = %q without a channel", n)
	}
	rec := notifytest.Attach(t, a)
	if err := s.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(rec.Events(t, notify.TypePanelUpdate)) != 1 || update.Load(a).Notified != "1.2.4" {
		t.Fatal("not announced once a channel exists")
	}
}

func TestDisabledMakesNoRequest(t *testing.T) {
	update.SetTunables(t, 15*time.Second, 1<<20, 10*time.Millisecond)
	a, f, s := newEnv(t, "v1.2.3", testutil.WithSettings(map[string]any{update.KeyEnabled: false}))
	f.answer(http.StatusOK, release("v1.2.4", ""), "")
	if err := s.Check(t.Context()); !errors.Is(err, update.ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if err := a.Scheduler.RunNow(update.JobCheck); err != nil {
		t.Fatal(err)
	}
	s.Boot()
	time.Sleep(100 * time.Millisecond)
	if n := f.count(); n != 0 {
		t.Fatalf("%d requests while update_check is off", n)
	}
	if st := update.StatusOf(a); st.Enabled || st.Latest != nil || st.CheckedAt != nil {
		t.Fatalf("status = %+v", st)
	}
	for _, j := range a.Scheduler.Status() {
		if j.Name == update.JobCheck && j.LastError != "" {
			t.Fatalf("job error = %q", j.LastError)
		}
	}
}

func TestJobAndStartCheck(t *testing.T) {
	update.SetTunables(t, 15*time.Second, 1<<20, 10*time.Millisecond)
	a, f, s := newEnv(t, "v1.2.3")
	f.answer(http.StatusOK, release("v1.2.4", ""), "")
	found := false
	for _, j := range a.Scheduler.Status() {
		found = found || (j.Name == update.JobCheck && j.Spec == update.JobCheckSpec)
	}
	if !found || update.JobCheckSpec != "37 5 * * *" {
		t.Fatalf("job %s not registered: %+v", update.JobCheck, a.Scheduler.Status())
	}
	if err := a.Scheduler.RunNow(update.JobCheck); err != nil {
		t.Fatal(err)
	}
	if f.count() != 1 || update.Load(a).Latest == nil {
		t.Fatalf("job made %d requests", f.count())
	}

	// The check after start is skipped while the last one is recent…
	s.Boot()
	time.Sleep(150 * time.Millisecond)
	if n := f.count(); n != 1 {
		t.Fatalf("start check ran despite a recent check (%d requests)", n)
	}
	// …and runs when it is older than 12 hours.
	st := update.Load(a)
	old := time.Now().Add(-13 * time.Hour).UTC()
	st.CheckedAt = &old
	if err := a.Settings.Set(map[string]any{update.KeyState: st}); err != nil {
		t.Fatal(err)
	}
	s.Boot()
	deadline := time.Now().Add(5 * time.Second)
	for f.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if n := f.count(); n != 2 {
		t.Fatalf("start check made %d requests in total, want 2", n)
	}
}

// Closing the App cancels a pending start check and a running request.
func TestStopCancels(t *testing.T) {
	update.SetTunables(t, 15*time.Second, 1<<20, time.Hour)
	a, f, s := newEnv(t, "v1.2.3")
	f.answer(http.StatusOK, release("v1.2.4", ""), "")
	f.set(func(f *fakeGitHub) { f.delay = 10 * time.Second })
	s.Boot()
	done := make(chan error, 1)
	go func() { done <- s.Check(context.Background()) }()
	deadline := time.Now().Add(5 * time.Second)
	for f.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	start := time.Now()
	if err := a.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || time.Since(start) > 3*time.Second {
		t.Fatalf("check after Close = %v (took %s)", err, time.Since(start))
	}
	if err := update.Of(a).Check(t.Context()); !errors.Is(err, update.ErrStopped) {
		t.Fatalf("check after Close = %v", err)
	}
	if n := f.count(); n != 1 {
		t.Fatalf("%d requests (the start check must not run after Close)", n)
	}
}

func TestDefaultClientUsesTheEnvironmentProxy(t *testing.T) {
	c := update.DefaultClient()
	// nil = http.DefaultTransport, whose Proxy is http.ProxyFromEnvironment (HTTPS_PROXY, NO_PROXY).
	if c.Transport != nil || c.Timeout != 15*time.Second || c.CheckRedirect == nil {
		t.Fatalf("client = %+v", c)
	}
}
