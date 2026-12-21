package static

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/service/siteasset"
	"github.com/linusxiong/ggboard/internal/settings"
)

// BuildBrand is the site name the frontend build writes into its HTML (web/index.html and the pages
// web/scripts/prerender.mjs writes) and into manifest.webmanifest. Every occurrence in an HTML document is a brand
// slot: <title>, application-name (where web/src/stores/site.ts reads the name), apple-mobile-web-app-title,
// og:title, the description, <noscript>, and the word marks and footer of the prerendered pages.
const BuildBrand = "GG Bond"

const (
	// ManifestFile is the web app manifest: its name, short_name, description and icons carry the brand too (the name
	// and icon of an installed app and of a home-screen shortcut).
	ManifestFile = "manifest.webmanifest"
	// LandingFile is the landing page, the only document whose boot payload has the plans.
	LandingFile = "index.html"
)

// Site is what the settings change in the served documents (docs/BRANDING.md §5).
type Site struct {
	Name        string // "" = BuildBrand
	Description string // "" = the build's description (with Name in it)

	Logo     string // http(s) URL or /brand/ path; "" = the built-in mark
	LogoDark string // "" = Logo; ignored without a Logo
	WordMark bool   // logo_display "image": the logo alone, the name only for screen readers; ignored without a Logo
	Favicon  Icon   // zero = the built-in icons

	Accent     string // data-accent; "" = the default
	HeroEffect string // data-hero-effect
	// Slots are the administrator's texts by data-slot name; "" keeps the built-in text.
	Slots map[string]string
}

// Icon is the image of the browser tab, the home screen and the manifest.
type Icon struct {
	URL           string
	ContentType   string // "" = unknown
	Width, Height int    // 0 = unknown
}

func (s Site) normalized() Site {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		s.Name = BuildBrand
	}
	// A meta description is one line; app_description is edited in a textarea.
	s.Description = strings.Join(strings.Fields(s.Description), " ")
	s.Logo, s.LogoDark, s.Favicon.URL = imageURL(s.Logo), imageURL(s.LogoDark), imageURL(s.Favicon.URL)
	if s.Logo == "" {
		s.LogoDark, s.WordMark = "", false
	}
	if s.Accent == settings.DefaultAccent {
		s.Accent = ""
	}
	return s
}

// imageURL returns v when it is an http(s) URL or the path of an uploaded image, else "".
func imageURL(v string) string {
	v = strings.TrimSpace(v)
	if _, _, ok := model.ParseSiteAssetPath(v); ok {
		return v
	}
	if l := strings.ToLower(v); strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
		return v
	}
	return ""
}

// siteOf reads the Site from the settings of a.
func siteOf(a *app.App, assets *siteasset.Store) Site {
	st := a.Settings
	s := Site{
		Name:        st.String("app_name"),
		Description: st.String("app_description"),
		Logo:        st.String("logo"),
		LogoDark:    st.String("logo_dark"),
		WordMark:    st.String("logo_display") == settings.LogoImage,
		Favicon:     Icon{URL: st.String("favicon")},
		Accent:      st.String("brand_accent"),
		HeroEffect:  st.String("landing_hero_effect"),
	}
	if s.Favicon.URL == "" {
		s.Favicon.URL = s.Logo
	}
	if _, _, uploaded := model.ParseSiteAssetPath(s.Favicon.URL); uploaded && assets != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if info, err := assets.Stat(ctx, s.Favicon.URL); err == nil {
			s.Favicon.ContentType, s.Favicon.Width, s.Favicon.Height = info.ContentType, info.Width, info.Height
		} else {
			a.Log.Warn("the favicon could not be read", "path", s.Favicon.URL, "err", err)
		}
	}
	if s.Favicon.ContentType == "" {
		s.Favicon.ContentType = imageType(s.Favicon.URL)
	}
	text := st.LandingContent()["zh-CN"] // the prerendered pages are Chinese
	s.Slots = map[string]string{
		"hero.eyebrow": text.Eyebrow, "hero.title": text.Title, "hero.highlight": text.Highlight,
		"hero.subtitle": text.Subtitle, "hero.cta_primary": text.CTAPrimary, "hero.cta_secondary": text.CTASecondary,
	}
	return s
}

// imageType guesses the type of the image at an external URL from its extension; "" = unknown.
func imageType(url string) string {
	url, _, _ = strings.Cut(url, "#")
	url, _, _ = strings.Cut(url, "?")
	switch strings.ToLower(path.Ext(url)) {
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".ico":
		return "image/x-icon"
	}
	return ""
}

// document is an HTML document or the manifest rewritten for the running site.
type document struct {
	version uint64 // settings version
	plans   []byte // the plan list in it (LandingFile)
	encoded
}

// encoded is a body kept in memory with its gzip encoding (the standard library has no brotli encoder, and these files
// are a few KB).
type encoded struct {
	raw, gz      []byte // gz nil = only the raw body is served
	etag, gzETag string
}

func (d *document) current(version uint64, plans []byte) bool {
	// The plan list keeps its slice while it does not change, so this compares two pointers.
	return d != nil && d.version == version && bytes.Equal(d.plans, plans)
}

// document returns f rewritten for the current settings and plans. It is built when one of them changed, by one request
// at a time; the others wait for it, so that whoever saved a setting sees it on the next page load.
func (h *Handler) document(f *file) (*document, error) {
	version, plans := h.inputs(f)
	if d := f.doc.Load(); d.current(version, plans) {
		return d, nil
	}
	h.buildMu.Lock()
	defer h.buildMu.Unlock()
	version, plans = h.inputs(f)
	if d := f.doc.Load(); d.current(version, plans) {
		return d, nil
	}
	// The version was read before the values: a change in between only means building once more.
	d, err := h.render(f, plans)
	if err != nil {
		return nil, err
	}
	d.version = version
	f.doc.Store(d)
	return d, nil
}

func (h *Handler) inputs(f *file) (version uint64, plans []byte) {
	version = h.version()
	if f.name == LandingFile && h.bootPlans != nil {
		plans = h.bootPlans()
	}
	return version, plans
}

func (h *Handler) render(f *file, plans []byte) (*document, error) {
	src, err := h.read(f.name)
	if err != nil {
		return nil, err
	}
	site := h.site().normalized()
	var raw []byte
	if f.html {
		var config []byte
		if h.bootConfig != nil {
			config = h.bootConfig()
		}
		raw = rewriteHTML(src, site, bootScript(config, plans))
	} else if raw, err = rewriteManifest(src, site); err != nil {
		return nil, err
	}
	var gz bytes.Buffer
	zw, err := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err = zw.Write(raw); err != nil {
		return nil, err
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return &document{plans: plans, encoded: encoded{raw: raw, gz: gz.Bytes(), etag: etagOf(raw), gzETag: etagOf(gz.Bytes())}}, nil
}

func (h *Handler) read(name string) ([]byte, error) {
	rs, err := h.open(name)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	return io.ReadAll(rs)
}

// rewriteManifest puts s into the web app manifest: name and short_name, the description (app_description, else the
// build's with the name swapped) and the icons.
func rewriteManifest(doc []byte, s Site) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(doc, &m); err != nil {
		return nil, fmt.Errorf("static: %s: %w", ManifestFile, err)
	}
	m["name"] = s.Name
	m["short_name"] = s.Name
	if s.Description != "" {
		m["description"] = s.Description
	} else if d, ok := m["description"].(string); ok {
		m["description"] = strings.ReplaceAll(d, BuildBrand, s.Name)
	}
	if ic := s.Favicon; ic.URL != "" {
		// A browser skips an icon without sizes; "any" is right for an SVG and the best answer when the size is unknown.
		icon := map[string]string{"src": ic.URL, "sizes": "any", "purpose": "any"}
		if ic.ContentType != "" {
			icon["type"] = ic.ContentType
		}
		if ic.Width > 0 && ic.Height > 0 && ic.ContentType != "image/svg+xml" {
			icon["sizes"] = fmt.Sprintf("%dx%d", ic.Width, ic.Height)
		}
		m["icons"] = []any{icon}
	}
	return json.Marshal(m)
}
