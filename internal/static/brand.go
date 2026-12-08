package static

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
)

// BuildBrand is the site name the frontend build writes into its HTML (web/index.html and the pages
// web/scripts/prerender.mjs writes) and into manifest.webmanifest. Every occurrence in an HTML document is a brand
// slot: <title>, application-name (where web/src/stores/site.ts reads the name), apple-mobile-web-app-title,
// og:title, the description, <noscript>, and the word marks and footer of the prerendered pages.
const BuildBrand = "GG Bond"

// ManifestFile is the web app manifest: its name, short_name and description carry the brand too (the name of an
// installed app and of a home-screen shortcut).
const ManifestFile = "manifest.webmanifest"

// brandMarkAttr marks the built-in logo svg (web/src/components/Logo.tsx). On prerendered pages each one is swapped
// for logoTag when the site has a logo.
const brandMarkAttr = "data-brand-mark"

// Brand is the site identity HTML documents and the manifest are served with: settings app_name, app_description
// and logo.
type Brand struct {
	Name        string // "" = BuildBrand
	Description string // "" = the build's description (with Name in it)
	Logo        string // http(s) URL; "" = the built-in mark
}

func (b Brand) normalized() Brand {
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" {
		b.Name = BuildBrand
	}
	// A meta description is one line; app_description is edited in a textarea.
	b.Description = strings.Join(strings.Fields(b.Description), " ")
	b.Logo = strings.TrimSpace(b.Logo)
	if l := strings.ToLower(b.Logo); !strings.HasPrefix(l, "https://") && !strings.HasPrefix(l, "http://") {
		b.Logo = ""
	}
	return b
}

// isBuild reports whether the built files already carry b: they are then served as built (precompressed).
func (b Brand) isBuild() bool { return b.Name == BuildBrand && b.Description == "" && b.Logo == "" }

var descriptionMeta = regexp.MustCompile(`<meta\s+(?:name="description"|property="og:description")\s+content="[^"]*"`)

// brandHTML puts b into an HTML document of the build: the name into every brand slot, the description into the
// description and og:description metas, and the logo into `<meta name="gg-logo">` (read by web/src/stores/site.ts)
// and in place of the built-in marks of a prerendered page.
func brandHTML(doc []byte, b Brand) []byte {
	s := string(doc)
	if b.Name != BuildBrand {
		s = strings.ReplaceAll(s, BuildBrand, html.EscapeString(b.Name))
	}
	if b.Description != "" {
		desc := html.EscapeString(b.Description)
		s = descriptionMeta.ReplaceAllStringFunc(s, func(m string) string {
			i := strings.LastIndex(m, `content="`) + len(`content="`)
			return m[:i] + desc + `"`
		})
	}
	if b.Logo != "" {
		s = swapBrandMarks(s, logoTag(b.Logo))
		meta := `<meta name="gg-logo" content="` + html.EscapeString(b.Logo) + `">`
		if i := strings.Index(s, "</head>"); i >= 0 {
			s = s[:i] + meta + "\n  " + s[i:]
		}
	}
	return []byte(s)
}

// logoTag is the custom-logo <img> of web/src/components/Logo.tsx; keep the two in step.
func logoTag(logo string) string {
	return `<img src="` + html.EscapeString(logo) + `" width="28" height="28" alt="" decoding="async" class="size-7 shrink-0 object-contain">`
}

// swapBrandMarks replaces every <svg> element that carries brandMarkAttr with tag.
func swapBrandMarks(s, tag string) string {
	var out strings.Builder
	for {
		i := strings.Index(s, brandMarkAttr)
		if i < 0 {
			break
		}
		start := strings.LastIndex(s[:i], "<svg")
		end := strings.Index(s[i:], "</svg>")
		if start < 0 || end < 0 {
			out.WriteString(s[:i+len(brandMarkAttr)])
			s = s[i+len(brandMarkAttr):]
			continue
		}
		out.WriteString(s[:start])
		out.WriteString(tag)
		s = s[i+end+len("</svg>"):]
	}
	out.WriteString(s)
	return out.String()
}

// brandManifest puts b into the web app manifest: name and short_name, and the description (app_description, else
// the build's with the name swapped).
func brandManifest(doc []byte, b Brand) ([]byte, error) {
	var m map[string]any
	if err := json.Unmarshal(doc, &m); err != nil {
		return nil, fmt.Errorf("static: %s: %w", ManifestFile, err)
	}
	m["name"] = b.Name
	m["short_name"] = b.Name
	if b.Description != "" {
		m["description"] = b.Description
	} else if d, ok := m["description"].(string); ok {
		m["description"] = strings.ReplaceAll(d, BuildBrand, b.Name)
	}
	return json.Marshal(m)
}

// brandedFile is a file of the build rewritten for one brand, with its gzip encoding (no brotli encoder in the
// standard library; these files are a few KB).
type brandedFile struct {
	brand        Brand
	raw, gz      []byte
	etag, gzETag string
}

// branded returns f rewritten for b, cached until the brand changes.
func (h *Handler) branded(f *file, b Brand) (*brandedFile, error) {
	if v, ok := h.brandCache.Load(f.name); ok {
		if bf := v.(*brandedFile); bf.brand == b {
			return bf, nil
		}
	}
	rs, err := h.open(f.name)
	if err != nil {
		return nil, err
	}
	src, err := io.ReadAll(rs)
	rs.Close()
	if err != nil {
		return nil, err
	}
	var raw []byte
	if f.html {
		raw = brandHTML(src, b)
	} else if raw, err = brandManifest(src, b); err != nil {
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
	bf := &brandedFile{brand: b, raw: raw, gz: gz.Bytes(), etag: etagOf(raw), gzETag: etagOf(gz.Bytes())}
	h.brandCache.Store(f.name, bf)
	return bf, nil
}
