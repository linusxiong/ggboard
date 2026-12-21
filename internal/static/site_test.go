package static_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/static"
)

const (
	lightPath = "/brand/0123456789abcdef0123456789abcdef.png"
	darkPath  = "/brand/fedcba9876543210fedcba9876543210.svg"
)

// slottedHTML is a landing page with the text slots of docs/BRANDING.md §5, serialized the way browsers and build
// tools do it: ">" inside attribute values, self-closing metas, single quotes, no quotes, slots that are not last.
const slottedHTML = `<!doctype html>
<html lang="zh-CN" dir="ltr">
  <head>
    <title>GG Bond</title>
    <link rel="icon" href="/favicon.svg" type="image/svg+xml" />
    <link rel="apple-touch-icon" href="/apple-touch-icon.png" sizes="180x180" />
    <link rel="stylesheet" crossorigin href="/assets/index-a.css">
    <script>if (1 < 2) document.title = "</div>"</script>
  </head>
  <body>
    <div id="root"><header><span class="inline-flex [&>svg]:size-7"><svg data-brand-mark="" width="28"><g><svg></svg></g></svg><span class="text-headline tracking-tight">GG Bond</span></span></header>
    <p class="[&>b]:x" data-slot="hero.eyebrow">eyebrow &amp; more</p>
    <h1><span data-slot='hero.title'>Built-in GG Bond title</span><em data-slot=hero.highlight >highlight</em></h1>
    <p data-slot="hero.subtitle" id="late">subtitle</p>
    <a href="/register"><span data-slot="hero.cta_primary"></span></a>
    <a href="/login"><span data-slot="hero.cta_secondary">with <b>markup</b></span></a>
    <span data-slot="hero.unknown">unknown</span>
    </div>
  </body>
</html>
`

func slottedDist() fstest.MapFS {
	fsys := brandDist()
	fsys["index.html"] = &fstest.MapFile{Data: []byte(slottedHTML)}
	delete(fsys, "index.html.br")
	delete(fsys, "index.html.gz")
	return fsys
}

func mustContain(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("lacks %s", w)
		}
	}
	if t.Failed() {
		t.Fatalf("document:\n%s", body)
	}
}

func TestLogoVariants(t *testing.T) {
	const ext = "https://cdn.example.com/logo.svg?a=1&b=2"
	const extEsc = "https://cdn.example.com/logo.svg?a=1&amp;b=2"
	name := func(class string) string { return `<span class="` + class + `">GG Bond</span></span></header>` }
	for _, tc := range []struct {
		label string
		site  static.Site
		mark  string // the logo and the name after it
		metas string
	}{
		{"icon and name", static.Site{Logo: " " + ext + " "},
			`<img src="` + extEsc + `" width="28" height="28" alt="" decoding="async" class="size-7 shrink-0 object-contain">` + name("text-headline tracking-tight"),
			`<meta name="gg-logo" content="` + extEsc + `">`},
		{"uploaded, light and dark", static.Site{Logo: lightPath, LogoDark: darkPath},
			`<img src="` + lightPath + `" width="28" height="28" alt="" decoding="async" class="size-7 shrink-0 object-contain brand-logo-light">` +
				`<img src="` + darkPath + `" width="28" height="28" alt="" decoding="async" loading="lazy" class="size-7 shrink-0 object-contain brand-logo-dark">` +
				name("text-headline tracking-tight"),
			`<meta name="gg-logo" content="` + lightPath + `">` + "\n  " + `<meta name="gg-logo-dark" content="` + darkPath + `">`},
		{"word mark", static.Site{Logo: lightPath, WordMark: true},
			`<img src="` + lightPath + `" height="28" alt="" decoding="async" class="h-7 w-auto max-w-40 shrink-0 object-contain">` + name("sr-only"),
			`<meta name="gg-logo" content="` + lightPath + `">` + "\n  " + `<meta name="gg-logo-display" content="image">`},
		{"word mark, light and dark", static.Site{Logo: lightPath, LogoDark: darkPath, WordMark: true},
			`<img src="` + lightPath + `" height="28" alt="" decoding="async" class="h-7 w-auto max-w-40 shrink-0 object-contain brand-logo-light">` +
				`<img src="` + darkPath + `" height="28" alt="" decoding="async" loading="lazy" class="h-7 w-auto max-w-40 shrink-0 object-contain brand-logo-dark">` + name("sr-only"),
			`<meta name="gg-logo-dark" content="` + darkPath + `">` + "\n  " + `<meta name="gg-logo-display" content="image">`},
	} {
		t.Run(tc.label, func(t *testing.T) {
			e := siteRouter(t, slottedDist(), tc.site)
			body := get(t, e.Engine, "/", "").body
			mustContain(t, body, `<span class="inline-flex [&>svg]:size-7">`+tc.mark, tc.metas+"\n  </head>")
			if strings.Contains(body, "data-brand-mark") || strings.Contains(body, "<svg") {
				t.Fatalf("the built-in mark is still there\n%s", body)
			}
			// The shell has no mark but the metas, where the app reads the logo before its first request.
			mustContain(t, get(t, e.Engine, "/orders", "").body, tc.metas)
		})
	}
}

func TestSlotsTakeTheAdministratorsTexts(t *testing.T) {
	evil := `</script><b data-slot="hero.title">GG Bond</b> & "x"`
	e := siteRouter(t, slottedDist(), static.Site{Name: "Acme", Slots: map[string]string{
		"hero.eyebrow": evil, "hero.title": "自己的标题", "hero.highlight": "亮点", "hero.subtitle": "副标题",
		"hero.cta_primary": "注册", "hero.cta_secondary": "登录", "hero.unknown": "",
	}})
	body := get(t, e.Engine, "/", "").body
	mustContain(t, body,
		// Escaped, and "GG Bond" in an administrator's text is not a brand slot.
		`<p class="[&>b]:x" data-slot="hero.eyebrow">&lt;/script&gt;&lt;b data-slot=&#34;hero.title&#34;&gt;GG Bond&lt;/b&gt; &amp; &#34;x&#34;</p>`,
		`<span data-slot='hero.title'>自己的标题</span>`,
		`<em data-slot=hero.highlight >亮点</em>`,
		`<p data-slot="hero.subtitle" id="late">副标题</p>`,
		`<span data-slot="hero.cta_primary">注册</span>`,
		`<span data-slot="hero.cta_secondary">with <b>markup</b></span>`, // not a text slot: left alone
		`<span data-slot="hero.unknown">unknown</span>`,
		`<script>if (1 < 2) document.title = "</div>"</script>`,
	)

	// Without texts the built-in ones stay, with the site's name.
	e.set(static.Site{Name: "Acme"})
	mustContain(t, get(t, e.Engine, "/", "").body, `data-slot="hero.eyebrow">eyebrow &amp; more</p>`, `<span data-slot='hero.title'>Built-in Acme title</span>`)
}

func TestAccentAndHeroEffectOnTheRootElement(t *testing.T) {
	e := siteRouter(t, slottedDist(), static.Site{Accent: "purple", HeroEffect: "aurora"})
	for _, p := range []string{"/", "/login", "/admin/settings"} {
		mustContain(t, get(t, e.Engine, p, "").body, `<html lang="zh-CN" dir="ltr" data-accent="purple" data-hero-effect="aurora">`)
	}
	e.set(static.Site{Accent: "blue", HeroEffect: "none"})
	mustContain(t, get(t, e.Engine, "/", "").body, `<html lang="zh-CN" dir="ltr" data-hero-effect="none">`)

	// Attributes the build already has are replaced, not repeated.
	fsys := slottedDist()
	fsys["index.html"] = &fstest.MapFile{Data: []byte(`<!DOCTYPE html><HTML data-hero-effect='network' lang=zh-CN data-accent="x"><body></body></HTML>`)}
	e = siteRouter(t, fsys, static.Site{HeroEffect: "aurora"})
	if b := get(t, e.Engine, "/", "").body; b != `<!DOCTYPE html><html data-hero-effect="aurora" lang="zh-CN"><body></body></HTML>` {
		t.Fatalf("document = %s", b)
	}
}

func TestFaviconReplacesTheIcons(t *testing.T) {
	icons := func(t *testing.T, e *siteServer) []map[string]string {
		t.Helper()
		var m struct{ Icons []map[string]string }
		if err := json.Unmarshal([]byte(get(t, e.Engine, "/"+static.ManifestFile, "").body), &m); err != nil {
			t.Fatal(err)
		}
		return m.Icons
	}
	e := siteRouter(t, slottedDist(), static.Site{Favicon: static.Icon{URL: lightPath, ContentType: "image/png", Width: 512, Height: 512}})
	mustContain(t, get(t, e.Engine, "/", "").body,
		`<link rel="icon" href="`+lightPath+`" type="image/png">`, `<link rel="apple-touch-icon" href="`+lightPath+`">`,
		`<link rel="stylesheet" crossorigin href="/assets/index-a.css">`)
	if ic := icons(t, e); len(ic) != 1 || ic[0]["src"] != lightPath || ic[0]["sizes"] != "512x512" || ic[0]["type"] != "image/png" {
		t.Fatalf("manifest icons = %v", ic)
	}

	// An address that says nothing about the format or the size.
	e.set(static.Site{Favicon: static.Icon{URL: "https://cdn.example.com/icon"}})
	mustContain(t, get(t, e.Engine, "/", "").body, `<link rel="icon" href="https://cdn.example.com/icon">`)
	if ic := icons(t, e); len(ic) != 1 || ic[0]["sizes"] != "any" || ic[0]["type"] != "" {
		t.Fatalf("manifest icons = %v", ic)
	}

	e.set(static.Site{})
	mustContain(t, get(t, e.Engine, "/", "").body, `<link rel="icon" href="/favicon.svg" type="image/svg+xml" />`)
	if ic := icons(t, e); len(ic) != 1 || ic[0]["src"] != "/favicon.svg" {
		t.Fatalf("manifest icons = %v", ic)
	}
}

var bootRe = regexp.MustCompile(`(?s)<script type="application/json" id="gg-data">(.*?)</script>`)

// boot returns the parsed payload of a document.
func boot(t *testing.T, body string) map[string]json.RawMessage {
	t.Helper()
	m := bootRe.FindAllStringSubmatch(body, -1)
	if len(m) != 1 || !strings.Contains(body, m[0][0]+"</body>") {
		t.Fatalf("%d payloads right before </body>\n%s", len(m), body)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(m[0][1]), &out); err != nil {
		t.Fatalf("payload: %v\n%s", err, m[0][1])
	}
	return out
}

func TestBootPayload(t *testing.T) {
	e := siteRouter(t, slottedDist(), static.Site{})
	config := []byte(`{"app_name":"</script><script>alert(1)</script>"}`) // not escaped by whoever encoded it
	var plans atomic.Pointer[[]byte]
	plans.Store(&[]byte{'[', ']'})
	e.h.SetBoot(func() []byte { return config }, func() []byte { return *plans.Load() })

	p := boot(t, get(t, e.Engine, "/", "").body)
	var cfg map[string]string
	if err := json.Unmarshal(p["config"], &cfg); err != nil || cfg["app_name"] != "</script><script>alert(1)</script>" || string(p["plans"]) != "[]" {
		t.Fatalf("payload = %s (%v)", p, err)
	}
	for _, path := range []string{"/dashboard", "/spa.html"} {
		if p := boot(t, get(t, e.Engine, path, "").body); p["config"] == nil || p["plans"] != nil {
			t.Fatalf("%s: payload = %s, want only the config", path, p)
		}
	}
	if m := get(t, e.Engine, "/"+static.ManifestFile, ""); strings.Contains(m.body, "gg-data") {
		t.Fatalf("manifest = %s", m.body)
	}

	// New plans, then none (the list could not be read): the document and its ETag follow.
	first := get(t, e.Engine, "/", "")
	next := []byte(`[{"name":"</script>\u2028"}]`)
	plans.Store(&next)
	r := get(t, e.Engine, "/", "", "If-None-Match", first.h.Get("ETag"))
	if r.code != http.StatusOK || !strings.Contains(string(boot(t, r.body)["plans"]), `\u003c/script\u003e`) {
		t.Fatalf("after a plan change: %d\n%s", r.code, r.body)
	}
	plans.Store(new([]byte))
	if p := boot(t, get(t, e.Engine, "/", "").body); p["plans"] != nil || p["config"] == nil {
		t.Fatalf("without plans: %s", p)
	}

	// A document without </body> gets the payload at its end.
	fsys := slottedDist()
	fsys["index.html"] = &fstest.MapFile{Data: []byte("<!doctype html><title>x</title><p>GG")}
	e = siteRouter(t, fsys, static.Site{})
	e.h.SetBoot(func() []byte { return []byte(`{}`) }, func() []byte { return nil })
	if b := get(t, e.Engine, "/", "").body; !strings.HasSuffix(b, `<p>GG<script type="application/json" id="gg-data">{"config":{}}</script>`) {
		t.Fatalf("document = %s", b)
	}
}

// A document is rewritten when something in it changed and by one request, not per visitor.
func TestDocumentsAreRewrittenOnlyOnChange(t *testing.T) {
	e := siteRouter(t, slottedDist(), static.Site{Name: "One"})
	var plans atomic.Pointer[[]byte]
	plans.Store(&[]byte{'[', ']'})
	e.h.SetBoot(func() []byte { return []byte(`{}`) }, func() []byte { return *plans.Load() })
	hit := func(n int) {
		t.Helper()
		var wg sync.WaitGroup
		for range n {
			wg.Go(func() {
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
				if rec.Code != http.StatusOK {
					t.Errorf("status %d", rec.Code)
				}
			})
		}
		wg.Wait()
	}
	hit(50)
	if n := e.builds.Load(); n != 1 {
		t.Fatalf("%d builds for 50 concurrent first visitors", n)
	}
	same := append([]byte{}, *plans.Load()...) // an equal list in another slice
	plans.Store(&same)
	hit(5)
	if n := e.builds.Load(); n != 1 {
		t.Fatalf("%d builds without a change", n)
	}
	for i := range 3 {
		b := fmt.Appendf(nil, `[%d]`, i)
		plans.Store(&b)
		hit(20)
	}
	if n := e.builds.Load(); n != 4 {
		t.Fatalf("%d builds after three plan changes", n)
	}
	e.set(static.Site{Name: "Two"})
	hit(20)
	if n := e.builds.Load(); n != 5 {
		t.Fatalf("%d builds after a settings change", n)
	}
}

type discard struct{ h http.Header }

func (d discard) Header() http.Header         { return d.h }
func (d discard) Write(p []byte) (int, error) { return len(p), nil }
func (d discard) WriteHeader(int)             {}

// BenchmarkDocument is GET / once the page is built: every visitor's first request.
func BenchmarkDocument(b *testing.B) {
	e := siteRouter(b, slottedDist(), static.Site{Name: "Acme", Logo: lightPath})
	config, plans := []byte(`{"app_name":"Acme"}`), []byte(`[{"name":"Basic"}]`)
	e.h.SetBoot(func() []byte { return config }, func() []byte { return plans })
	gin.SetMode(gin.ReleaseMode)
	defer gin.SetMode(gin.TestMode)
	bare := gin.New() // no middleware
	bare.NoRoute(e.h.Serve)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Accept-Encoding", "gzip, br")
			bare.ServeHTTP(discard{http.Header{}}, req)
		}
	})
}
