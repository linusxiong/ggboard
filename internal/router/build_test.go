package router_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/config"
	"github.com/linusxiong/ggboard/internal/router"
	"github.com/linusxiong/ggboard/internal/static"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// frontend writes a minimal build (index.html with head, one hashed asset) to a directory served as frontend.dir.
func frontend(t *testing.T, head string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"index.html":               "<!doctype html><html><head>" + head + "<title>GG Bond</title></head><body><div id=\"root\"></div></body></html>",
		"assets/index-AbCd1234.js": "console.log(1)",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestBuildHeaderOnEveryResponse(t *testing.T) {
	dir := frontend(t, `<meta name="ggboard-build" content="0123456789ab">`)
	a := testutil.NewTestApp(t, testutil.WithConfig(func(c *config.Config) { c.Frontend.Dir = dir }))
	e, err := router.New(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/healthz", 200},
		{http.MethodHead, "/healthz", 200},
		{http.MethodGet, "/api/v1/guest/config", 200},
		{http.MethodGet, "/api/v1/unknown", 404},
		{http.MethodGet, "/api/v1/user/me", 401},
		{http.MethodGet, "/assets/index-AbCd1234.js", 200},
		{http.MethodGet, "/assets/index-Gone0000.js", 404},
		{http.MethodGet, "/", 200},
		{http.MethodGet, "/dashboard", 200},
	} {
		rec := testutil.Do(t, e, tc.method, tc.path, nil, "")
		if rec.Code != tc.status {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.path, rec.Code, tc.status)
		}
		if got := rec.Header().Get(static.BuildHeader); got != "0123456789ab" {
			t.Errorf("%s %s: %s = %q", tc.method, tc.path, static.BuildHeader, got)
		}
	}
	// Answered by the health handler, not the SPA fallback.
	if rec := testutil.Do(t, e, http.MethodHead, "/healthz", nil, ""); !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("HEAD /healthz: Content-Type = %q", rec.Header().Get("Content-Type"))
	}
}

func TestNoBuildHeaderWithoutBuildID(t *testing.T) {
	dir := frontend(t, "")
	a := testutil.NewTestApp(t, testutil.WithConfig(func(c *config.Config) { c.Frontend.Dir = dir }))
	e, err := router.New(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/healthz", "/api/v1/guest/config", "/assets/index-AbCd1234.js", "/"} {
		rec := testutil.Do(t, e, http.MethodGet, p, nil, "")
		if len(rec.Header().Values(static.BuildHeader)) != 0 {
			t.Errorf("GET %s: unexpected %s = %q", p, static.BuildHeader, rec.Header().Get(static.BuildHeader))
		}
	}
}
