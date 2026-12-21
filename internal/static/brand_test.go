package static_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/static"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// shellHTML mirrors the brand slots of web/index.html after `vite build`.
const shellHTML = `<!doctype html>
<html lang="zh-CN" dir="ltr">
  <head>
    <title>GG Bond</title>
    <meta
      name="description"
      content="GG Bond — 简洁、美观、高性能的代理面板。A simple, beautiful and fast proxy panel."
    />
    <meta name="application-name" content="GG Bond" />
    <meta name="apple-mobile-web-app-title" content="GG Bond" />
    <meta property="og:title" content="GG Bond" />
    <meta property="og:description" content="简洁、美观、高性能的代理面板。" />
    <script type="module" crossorigin src="/assets/index-AbCd1234.js"></script>
  </head>
  <body>
    <div id="root"></div>
    <noscript>GG Bond 需要启用 JavaScript。GG Bond requires JavaScript.</noscript>
  </body>
</html>
`

// The landing snapshot prerender.mjs writes: the logo (Logo.tsx) and the footer carry the brand.
var landingHTML = strings.Replace(strings.Replace(shellHTML, "<title>GG Bond</title>", "<title>GG Bond — 简洁 · 美观 · 高性能</title>", 1),
	`<div id="root"></div>`,
	`<div id="root"><header><a href="/"><span class="inline-flex"><svg data-brand-mark="" width="28" height="28" viewBox="0 0 64 64"><defs><linearGradient id="_r_0_"><stop offset="0"></stop></linearGradient></defs><rect width="64" height="64"></rect></svg><span class="text-headline">GG Bond</span></span></a><svg class="icon"><path d="M0 0"></path></svg></header><footer><p>© 2026 GG Bond</p></footer></div>`, 1)

const manifestJSON = `{
  "name": "GG Bond",
  "short_name": "GG Bond",
  "description": "GG Bond — a simple, beautiful and fast proxy panel.",
  "start_url": "/dashboard",
  "icons": [{ "src": "/favicon.svg", "sizes": "any", "type": "image/svg+xml" }]
}
`

func brandDist() fstest.MapFS {
	fsys := dist()
	fsys["index.html"] = &fstest.MapFile{Data: []byte(landingHTML)}
	fsys["index.html.br"] = &fstest.MapFile{Data: []byte("BR-LANDING")}
	fsys["index.html.gz"] = &fstest.MapFile{Data: []byte("GZ-LANDING")}
	fsys["spa.html"] = &fstest.MapFile{Data: []byte(shellHTML)}
	fsys["spa.html.br"] = &fstest.MapFile{Data: []byte("BR-SHELL")}
	fsys[static.ManifestFile] = &fstest.MapFile{Data: []byte(manifestJSON)}
	return fsys
}

// siteServer serves fsys for a site a test can change.
type siteServer struct {
	*gin.Engine
	version uint64
	builds  atomic.Int32 // how often the site was read, i.e. documents were rewritten
	h       *static.Handler
}

// set changes the site as a settings save does.
func (s *siteServer) set(site static.Site) {
	s.version++
	s.h.SetSite(func() uint64 { return s.version }, func() static.Site { s.builds.Add(1); return site })
}

func siteRouter(t testing.TB, fsys fstest.MapFS, site static.Site) *siteServer {
	t.Helper()
	h, err := static.NewHandler(fsys)
	if err != nil {
		t.Fatal(err)
	}
	s := &siteServer{h: h}
	s.set(site)
	e := testutil.NewRouterWith(t, testutil.NewTestApp(t), func(gin.IRouter, *app.App) {})
	e.NoRoute(h.Serve)
	s.Engine = e
	return s
}

func gunzip(t *testing.T, body string) string {
	t.Helper()
	zr, err := gzip.NewReader(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Without a site (no settings behind the handler) everything is served as built, precompressed.
func TestWithoutASiteFilesAreServedAsBuilt(t *testing.T) {
	e := router(t, brandDist())
	if r := get(t, e, "/", "gzip, br"); r.body != "BR-LANDING" || r.h.Get("Content-Encoding") != "br" {
		t.Fatalf("landing = %q %v", r.body, r.h)
	}
	if r := get(t, e, "/"+static.ManifestFile, ""); r.body != manifestJSON {
		t.Fatalf("manifest = %q", r.body)
	}
}

// Empty and impossible values are the built-in ones: only the attributes on <html> differ from the build.
func TestDefaultSiteKeepsTheBuiltInBrand(t *testing.T) {
	for _, site := range []static.Site{
		{HeroEffect: "network"},
		{HeroEffect: "network", Name: "GG Bond", Accent: "blue"},
		{HeroEffect: "network", Name: "  ", Description: " \n ", Logo: "javascript:alert(1)", LogoDark: "/brand/x.png", WordMark: true, Favicon: static.Icon{URL: "/etc/passwd"}},
		{HeroEffect: "network", LogoDark: "https://cdn.example.com/dark.svg", WordMark: true}, // nothing without a logo
	} {
		e := siteRouter(t, brandDist(), site)
		want := strings.Replace(landingHTML, `<html lang="zh-CN" dir="ltr">`, `<html lang="zh-CN" dir="ltr" data-hero-effect="network">`, 1)
		if r := get(t, e.Engine, "/", ""); r.body != want {
			t.Fatalf("%+v: landing =\n%s", site, r.body)
		}
	}
}

func TestBrandNameReplacesEveryBrandSlot(t *testing.T) {
	srv := siteRouter(t, brandDist(), static.Site{Name: ` Acme <Cloud> & "Co" `})
	e := srv.Engine
	const esc = `Acme &lt;Cloud&gt; &amp; &#34;Co&#34;`

	r := get(t, e, "/", "")
	if r.code != 200 || strings.Contains(r.body, "GG Bond") || r.h.Get("Content-Encoding") != "" {
		t.Fatalf("landing = %d %v\n%s", r.code, r.h, r.body)
	}
	for _, want := range []string{
		"<title>" + esc + " — 简洁 · 美观 · 高性能</title>",
		`content="` + esc + ` — 简洁、美观、高性能的代理面板。A simple, beautiful and fast proxy panel."`,
		`<meta name="application-name" content="` + esc + `" />`,
		`<meta name="apple-mobile-web-app-title" content="` + esc + `" />`,
		`<meta property="og:title" content="` + esc + `" />`,
		`<span class="text-headline">` + esc + `</span>`,
		`<p>© 2026 ` + esc + `</p>`,
		`<noscript>` + esc + ` 需要启用 JavaScript。` + esc + ` requires JavaScript.</noscript>`,
		`<svg data-brand-mark=""`, // no logo: the built-in mark stays
	} {
		if !strings.Contains(r.body, want) {
			t.Fatalf("landing lacks %s\n%s", want, r.body)
		}
	}
	if strings.Contains(r.body, "gg-logo") {
		t.Fatal("no logo, yet a gg-logo meta")
	}
	if r.h.Get("Content-Security-Policy") != static.CSP || r.h.Get("Cache-Control") != static.CacheNoCache ||
		r.h.Get("X-Frame-Options") != "DENY" || r.h.Get("Content-Type") != "text/html; charset=utf-8" ||
		!strings.Contains(r.h.Get("Vary"), "Accept-Encoding") {
		t.Fatalf("headers = %v", r.h)
	}
	identity := r.body
	etag := r.h.Get("ETag")
	if c := get(t, e, "/", "", "If-None-Match", etag); c.code != http.StatusNotModified {
		t.Fatalf("conditional = %d", c.code)
	}

	gz := get(t, e, "/", "gzip, deflate, br")
	if gz.h.Get("Content-Encoding") != "gzip" || gz.h.Get("ETag") == etag || gunzip(t, gz.body) != identity {
		t.Fatalf("gzip = %v", gz.h)
	}

	// Deep links get the branded shell; assets are untouched.
	if s := get(t, e, "/admin/settings", ""); !strings.Contains(s.body, "<title>"+esc+"</title>") || strings.Contains(s.body, "GG Bond") {
		t.Fatalf("shell = %s", s.body)
	}
	if a := get(t, e, "/assets/index-AbCd1234.js", "br"); a.body != "BR-JS" {
		t.Fatalf("asset = %q", a.body)
	}

	// A rename applies to the next request.
	srv.set(static.Site{Name: "Next"})
	if r = get(t, e, "/", ""); !strings.Contains(r.body, "<title>Next — ") || r.h.Get("ETag") == etag {
		t.Fatalf("after rename = %v\n%s", r.h, r.body)
	}
}

func TestBrandDescriptionAndManifest(t *testing.T) {
	srv := siteRouter(t, brandDist(), static.Site{Name: "Acme", Description: "Fast\n  nodes & \"rules\""})
	e := srv.Engine
	r := get(t, e, "/", "")
	for _, want := range []string{
		`<meta name="description" content="Fast nodes &amp; &#34;rules&#34;">`,
		`<meta property="og:description" content="Fast nodes &amp; &#34;rules&#34;">`,
	} {
		if !strings.Contains(r.body, want) {
			t.Fatalf("landing lacks %s\n%s", want, r.body)
		}
	}

	m := get(t, e, "/"+static.ManifestFile, "")
	if m.h.Get("Content-Type") != "application/manifest+json" || m.h.Get("Content-Security-Policy") != "" {
		t.Fatalf("manifest headers = %v", m.h)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(m.body), &got); err != nil {
		t.Fatal(err)
	}
	if got["name"] != "Acme" || got["short_name"] != "Acme" || got["description"] != `Fast nodes & "rules"` ||
		got["start_url"] != "/dashboard" || got["icons"] == nil {
		t.Fatalf("manifest = %v", got)
	}

	srv.set(static.Site{Name: "Acme"})
	m = get(t, e, "/"+static.ManifestFile, "gzip")
	if err := json.Unmarshal([]byte(gunzip(t, m.body)), &got); err != nil {
		t.Fatal(err)
	}
	if got["description"] != "Acme — a simple, beautiful and fast proxy panel." {
		t.Fatalf("manifest description = %v", got["description"])
	}
}

// Settings app_name, app_description and logo reach the documents served by Mount.
func TestMountServesTheSiteBrand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(shellHTML), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, static.ManifestFile), []byte(manifestJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	a := testutil.NewTestApp(t)
	a.Cfg.Frontend.Dir = dir
	e := testutil.NewRouterWith(t, a, func(gin.IRouter, *app.App) {})
	if err := static.Mount(e, a); err != nil {
		t.Fatal(err)
	}
	if r := get(t, e, "/", ""); !strings.Contains(r.body, "<title>GG Bond</title>") {
		t.Fatalf("default brand = %s", r.body)
	}
	if err := a.Settings.Set(map[string]any{
		"app_name": "Acme", "app_description": "Acme proxies", "logo": "https://cdn.example.com/acme.png",
	}); err != nil {
		t.Fatal(err)
	}
	r := get(t, e, "/register", "")
	for _, want := range []string{
		"<title>Acme</title>", `content="Acme proxies"`, `<meta name="gg-logo" content="https://cdn.example.com/acme.png">`,
	} {
		if !strings.Contains(r.body, want) {
			t.Fatalf("lacks %s\n%s", want, r.body)
		}
	}
	if m := get(t, e, "/"+static.ManifestFile, ""); !bytes.Contains([]byte(m.body), []byte(`"name":"Acme"`)) {
		t.Fatalf("manifest = %s", m.body)
	}
}
