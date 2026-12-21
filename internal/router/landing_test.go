package router_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/linusxiong/ggboard/internal/config"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/router"
	"github.com/linusxiong/ggboard/internal/static"
	"github.com/linusxiong/ggboard/internal/testutil"
)

const landingPage = `<!doctype html><html lang="zh-CN" dir="ltr"><head><title>GG Bond</title>` +
	`<link rel="icon" href="/favicon.svg" type="image/svg+xml"></head><body><div id="root">` +
	`<svg data-brand-mark></svg><span class="x">GG Bond</span><h1 data-slot="hero.title">Built-in</h1></div></body></html>`

// The page a visitor gets first already has what GET /guest/config and GET /guest/plans answer, and follows every
// admin write (docs/BRANDING.md).
func TestLandingPageCarriesConfigAndPlans(t *testing.T) {
	dir := frontend(t, "")
	manifest := `{"name":"GG Bond","description":"GG Bond","icons":[{"src":"/favicon.svg"}]}`
	for name, body := range map[string]string{"index.html": landingPage, static.ShellFile: landingPage, static.ManifestFile: manifest} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := testutil.NewTestApp(t, testutil.WithConfig(func(c *config.Config) { c.Frontend.Dir = dir }))
	e, err := router.New(a)
	if err != nil {
		t.Fatal(err)
	}
	root := testutil.Login(t, a, testutil.CreateAdmin(t, a, "root@example.com"))
	group := &model.ServerGroup{Name: "Default"}
	if err := a.DB.Create(group).Error; err != nil {
		t.Fatal(err)
	}
	send := func(method, path string, body any) json.RawMessage {
		t.Helper()
		rec := testutil.Do(t, e, method, "/api/v1/admin"+path, body, root)
		if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		return testutil.Decode[json.RawMessage](t, rec)
	}
	api := func(path string) string {
		t.Helper()
		return string(testutil.Decode[json.RawMessage](t, testutil.Do(t, e, http.MethodGet, "/api/v1/guest/"+path, nil, "")))
	}
	page := func(path string) (string, map[string]json.RawMessage) {
		t.Helper()
		rec := testutil.DoWithHeaders(t, e, http.MethodGet, path, nil, "", map[string]string{"Accept-Encoding": "gzip"})
		zr, err := gzip.NewReader(rec.Body)
		if rec.Code != http.StatusOK || err != nil {
			t.Fatalf("%s: %d %v", path, rec.Code, err)
		}
		b, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?s)<script type="application/json" id="gg-data">(.*?)</script></body>`).FindSubmatch(b)
		if m == nil {
			t.Fatalf("no payload in\n%s", b)
		}
		var data map[string]json.RawMessage
		if err := json.Unmarshal(m[1], &data); err != nil {
			t.Fatal(err)
		}
		return string(b), data
	}
	inStep := func(step string) string {
		t.Helper()
		html, data := page("/")
		if string(data["plans"]) != api("plans") || string(data["config"]) != api("config") {
			t.Fatalf("%s: payload %s\nconfig %s\nplans %s", step, data, api("config"), api("plans"))
		}
		return html
	}

	inStep("fresh install")
	send(http.MethodPost, "/plans", map[string]any{"name": `</script><script>alert(1)</script>`, "group_id": group.ID, "transfer_enable": 1,
		"prices": map[string]int64{"monthly": 100}, "show": true, "sell": true})
	if html := inStep("plan created"); strings.Contains(html, "alert(1)</script>") || !strings.Contains(html, "alert(1)") {
		t.Fatalf("plan name:\n%s", html)
	}
	if _, data := page("/dashboard"); data["plans"] != nil || data["config"] == nil {
		t.Fatalf("another page: %s", data)
	}

	rec := testutil.DoWithHeaders(t, e, http.MethodPost, "/api/v1/admin/site/assets",
		[]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9"/>`), root, map[string]string{"Content-Type": "image/svg+xml"})
	testutil.ExpectStatus(t, rec, http.StatusOK)
	logo := testutil.Decode[struct{ URL string }](t, rec).URL
	send(http.MethodPut, "/settings", map[string]any{"app_name": "Acme", "logo": logo, "logo_display": "image", "brand_accent": "teal", "landing_hero_effect": "aurora",
		"landing_content": map[string]any{"zh-CN": map[string]any{"title": "a < b"}, "en": map[string]any{"title": "English"}}})
	html := inStep("settings saved")
	for _, want := range []string{
		`<html lang="zh-CN" dir="ltr" data-accent="teal" data-hero-effect="aurora">`, `<title>Acme</title>`,
		`<link rel="icon" href="` + logo + `" type="image/svg+xml">`, `<meta name="gg-logo" content="` + logo + `">`,
		`class="h-7 w-auto max-w-40 shrink-0 object-contain"><span class="sr-only">Acme</span>`, `<h1 data-slot="hero.title">a &lt; b</h1>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %s\n%s", want, html)
		}
	}
	if body := testutil.Do(t, e, http.MethodGet, "/"+static.ManifestFile, nil, "").Body.String(); !strings.Contains(body, `"src":"`+logo+`"`) || !strings.Contains(body, `"type":"image/svg+xml"`) {
		t.Errorf("manifest = %s", body)
	}

	// The plan table is gone: the page is still served, without plans or with the last ones it knew.
	if err := a.DB.Migrator().DropTable(&model.Plan{}); err != nil {
		t.Fatal(err)
	}
	page("/")
}

func TestBrandImages(t *testing.T) {
	dir := frontend(t, "")
	a := testutil.NewTestApp(t, testutil.WithConfig(func(c *config.Config) { c.Frontend.Dir = dir }))
	e, err := router.New(a)
	if err != nil {
		t.Fatal(err)
	}
	root := testutil.Login(t, a, testutil.CreateAdmin(t, a, "root@example.com"))
	data := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 9">` + strings.Repeat(`<path d="M0 0"/>`, 50) + `</svg>`)
	path := testutil.Decode[struct{ URL string }](t, testutil.DoWithHeaders(t, e, http.MethodPost, "/api/v1/admin/site/assets", data, root,
		map[string]string{"Content-Type": "image/svg+xml"})).URL

	rec := testutil.Do(t, e, http.MethodGet, path, nil, "")
	h := rec.Header()
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), data) || h.Get("Content-Type") != "image/svg+xml" ||
		h.Get("Cache-Control") != "public, max-age=31536000, immutable" || h.Get("X-Content-Type-Options") != "nosniff" ||
		h.Get("Content-Security-Policy") != "default-src 'none'; style-src 'unsafe-inline'; sandbox" {
		t.Fatalf("GET: %d %v", rec.Code, h)
	}
	tag := h.Get("ETag")
	if rec := testutil.Do(t, e, http.MethodHead, path, nil, ""); rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("ETag") != tag || rec.Header().Get("Content-Length") == "" {
		t.Errorf("HEAD: %d %v", rec.Code, rec.Header())
	}
	if rec := testutil.DoWithHeaders(t, e, http.MethodGet, path, nil, "", map[string]string{"If-None-Match": tag}); rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Errorf("If-None-Match: %d", rec.Code)
	}
	if rec := testutil.DoWithHeaders(t, e, http.MethodGet, path, nil, "", map[string]string{"Range": "bytes=0-3"}); rec.Code != http.StatusPartialContent || rec.Body.String() != "<svg" {
		t.Errorf("Range: %d %q", rec.Code, rec.Body)
	}
	gz := testutil.DoWithHeaders(t, e, http.MethodGet, path, nil, "", map[string]string{"Accept-Encoding": "gzip"})
	zr, err := gzip.NewReader(gz.Body)
	if err != nil || gz.Header().Get("Content-Encoding") != "gzip" || gz.Header().Get("ETag") == tag {
		t.Fatalf("gzip: %v %v", err, gz.Header())
	}
	if b, err := io.ReadAll(zr); err != nil || !bytes.Equal(b, data) {
		t.Errorf("gzip body: %v", err)
	}

	for _, p := range []string{"/brand", "/brand/", path + "/", path + "x", "/brand/" + strings.Repeat("0", 32) + ".svg", "/brand/../" + path[1:] + "/x", "/brand/index.html"} {
		rec := testutil.Do(t, e, http.MethodGet, p, nil, "")
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "<html") || strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: %d %q %v", p, rec.Code, rec.Body, rec.Header())
		}
	}
	if rec := testutil.Do(t, e, http.MethodPost, path, nil, ""); rec.Code == http.StatusOK {
		t.Errorf("POST: %d", rec.Code)
	}
}

// Visitors during admin writes: every page is whole, and the one after the last write is current.
func TestLandingPageUnderConcurrentWrites(t *testing.T) {
	dir := frontend(t, "")
	a := testutil.NewTestApp(t, testutil.WithConfig(func(c *config.Config) { c.Frontend.Dir = dir }))
	e, err := router.New(a)
	if err != nil {
		t.Fatal(err)
	}
	root := testutil.Login(t, a, testutil.CreateAdmin(t, a, "root@example.com"))
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if rec := testutil.Do(t, e, http.MethodGet, "/", nil, ""); rec.Code != http.StatusOK || !strings.HasSuffix(rec.Body.String(), "</script></body></html>") {
					t.Errorf("%d %s", rec.Code, rec.Body)
					return
				}
			}
		})
	}
	for _, name := range []string{"one", "two", "three", "four", "five"} {
		if rec := testutil.Do(t, e, http.MethodPut, "/api/v1/admin/settings", map[string]any{"app_name": name}, root); rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if body := testutil.Do(t, e, http.MethodGet, "/", nil, "").Body.String(); !strings.Contains(body, "<title>"+name+"</title>") || !strings.Contains(body, `"app_name":"`+name+`"`) {
			t.Fatalf("after saving %s:\n%s", name, body)
		}
	}
	close(stop)
	wg.Wait()
}
