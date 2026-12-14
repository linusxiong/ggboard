package admin_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/linusxiong/ggboard/internal/service/update"
	"github.com/linusxiong/ggboard/internal/testutil"
)

const updatePath = "/api/v1/admin/system/update"

// githubStub answers the latest-release request with status and body; it counts the requests.
type githubStub struct {
	*httptest.Server
	status atomic.Int32
	body   atomic.Value // string
	hits   atomic.Int32
}

func newGitHubStub(t *testing.T, e *opsEnv) *githubStub {
	t.Helper()
	g := &githubStub{}
	g.status.Store(http.StatusOK)
	g.body.Store(`{"tag_name":"v1.2.4","html_url":"https://github.com/linusxiong/ggboard/releases/tag/v1.2.4",` +
		`"published_at":"2026-12-20T08:00:00Z","body":"### Security\n- fixed","draft":false,"prerelease":false}`)
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.hits.Add(1)
		if r.URL.Path != "/repos/linusxiong/ggboard/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(int(g.status.Load()))
		_, _ = w.Write([]byte(g.body.Load().(string)))
	}))
	t.Cleanup(g.Close)
	update.Of(e.a).SetEndpoint(g.URL, g.Client())
	return g
}

// updateStatus mirrors UpdateStatus (docs/API.md "Panel updates") with raw JSON values, so nulls are visible.
type updateStatus struct {
	Enabled     bool            `json:"enabled"`
	Current     string          `json:"current"`
	CurrentBase *string         `json:"current_base"`
	Latest      json.RawMessage `json:"latest"`
	Available   bool            `json:"available"`
	CheckedAt   *string         `json:"checked_at"`
	Error       string          `json:"error"`
}

func TestAdminSystemUpdatePermissions(t *testing.T) {
	e := newOpsEnv(t)
	g := newGitHubStub(t, e)
	for _, rt := range []struct{ method, path string }{{http.MethodGet, updatePath}, {http.MethodPost, updatePath + "/check"}} {
		e.expect(t, rt.method, rt.path, nil, "", http.StatusUnauthorized)
		e.expect(t, rt.method, rt.path, nil, e.userTok, http.StatusForbidden)
		e.expect(t, rt.method, rt.path, nil, e.staffTok, http.StatusForbidden)
	}
	if g.hits.Load() != 0 {
		t.Fatal("a refused request reached GitHub")
	}

	// Before any check: the running version (tests run "test": not a release build) and nothing else.
	st := testutil.Decode[updateStatus](t, testutil.Do(t, e.r, http.MethodGet, updatePath, nil, e.adminTok))
	if !st.Enabled || st.Current != "test" || st.CurrentBase != nil || string(st.Latest) != "null" || st.Available ||
		st.CheckedAt != nil || st.Error != "" {
		t.Fatalf("status = %+v (latest %s)", st, st.Latest)
	}
	if g.hits.Load() != 0 {
		t.Fatal("GET must not contact GitHub")
	}
}

func TestAdminSystemUpdateCheck(t *testing.T) {
	e := newOpsEnv(t)
	e.a.Version = "v1.2.3-2-g5f6636e"
	g := newGitHubStub(t, e)

	st := testutil.Decode[updateStatus](t, testutil.Do(t, e.r, http.MethodPost, updatePath+"/check", nil, e.adminTok))
	var latest update.Release
	if err := json.Unmarshal(st.Latest, &latest); err != nil {
		t.Fatal(err)
	}
	if !st.Available || st.CurrentBase == nil || *st.CurrentBase != "1.2.3" || st.CheckedAt == nil || st.Error != "" ||
		latest.Version != "1.2.4" || latest.Tag != "v1.2.4" || !latest.Security || latest.PublishedAt == nil ||
		latest.URL != "https://github.com/linusxiong/ggboard/releases/tag/v1.2.4" || g.hits.Load() != 1 {
		t.Fatalf("status = %+v latest = %+v", st, latest)
	}
	if got := testutil.Decode[updateStatus](t, testutil.Do(t, e.r, http.MethodGet, updatePath, nil, e.adminTok)); !got.Available ||
		string(got.Latest) != string(st.Latest) {
		t.Fatalf("GET after the check = %+v", got)
	}

	// GitHub fails: 502 with the reason (in the request's language); the stored release stays and GET shows the error.
	g.status.Store(http.StatusInternalServerError)
	rec := testutil.Do(t, e.r, http.MethodPost, updatePath+"/check", nil, e.adminTok)
	if er := testutil.DecodeError(t, rec); er.Status != http.StatusBadGateway || er.Code != "update_check_failed" ||
		er.Message != "GitHub answered HTTP 500" {
		t.Fatalf("error = %+v", er)
	}
	rec = testutil.DoWithHeaders(t, e.r, http.MethodPost, updatePath+"/check", nil, e.adminTok, map[string]string{"Accept-Language": "zh-CN,zh;q=0.9"})
	if er := testutil.DecodeError(t, rec); er.Status != http.StatusBadGateway || er.Message != "GitHub 返回了 HTTP 500" {
		t.Fatalf("zh error = %+v", er)
	}
	got := testutil.Decode[updateStatus](t, testutil.DoWithHeaders(t, e.r, http.MethodGet, updatePath, nil, e.adminTok,
		map[string]string{"Accept-Language": "zh-CN"}))
	if !got.Available || got.Error != "GitHub 返回了 HTTP 500" || string(got.Latest) != string(st.Latest) || *got.CheckedAt != *st.CheckedAt {
		t.Fatalf("GET after a failed check = %+v", got)
	}
	if en := testutil.Decode[updateStatus](t, testutil.Do(t, e.r, http.MethodGet, updatePath, nil, e.adminTok)); en.Error != "GitHub answered HTTP 500" {
		t.Fatalf("en error = %q", en.Error)
	}

	// Turned off: 409 and no request.
	if err := e.a.Settings.Set(map[string]any{update.KeyEnabled: false}); err != nil {
		t.Fatal(err)
	}
	hits := g.hits.Load()
	rec = testutil.DoWithHeaders(t, e.r, http.MethodPost, updatePath+"/check", nil, e.adminTok, map[string]string{"Accept-Language": "zh-CN"})
	if er := testutil.DecodeError(t, rec); er.Status != http.StatusConflict || er.Code != "update_check_disabled" ||
		er.Message != "已关闭检查更新（update_check）" || g.hits.Load() != hits {
		t.Fatalf("disabled = %+v", er)
	}
	if got := testutil.Decode[updateStatus](t, testutil.Do(t, e.r, http.MethodGet, updatePath, nil, e.adminTok)); got.Enabled {
		t.Fatalf("enabled = %v", got.Enabled)
	}
}

// update_check is a site setting; update_state is managed by the checker and refused by PUT /admin/settings.
func TestAdminUpdateSettings(t *testing.T) {
	e := newOpsEnv(t)
	var resp map[string]json.RawMessage
	if err := json.Unmarshal(e.expect(t, http.MethodGet, "/api/v1/admin/settings", nil, e.adminTok, http.StatusOK), &resp); err != nil {
		t.Fatal(err)
	}
	var data struct {
		Site map[string]any `json:"site"`
	}
	if err := json.Unmarshal(resp["data"], &data); err != nil {
		t.Fatal(err)
	}
	if data.Site["update_check"] != true {
		t.Fatalf("site = %v", data.Site)
	}
	if _, ok := data.Site["update_state"]; ok {
		t.Fatal("update_state must stay hidden")
	}
	rec := testutil.Do(t, e.r, http.MethodPut, "/api/v1/admin/settings", map[string]any{"update_state": map[string]any{"notified": "9.9.9"}}, e.adminTok)
	if er := testutil.DecodeError(t, rec); er.Status != http.StatusBadRequest || len(er.Errors["update_state"]) != 1 {
		t.Fatalf("PUT update_state = %+v", er)
	}
	e.expect(t, http.MethodPut, "/api/v1/admin/settings", map[string]any{"update_check": false}, e.adminTok, http.StatusOK)
	if update.Enabled(e.a) {
		t.Fatal("update_check not saved")
	}
}
