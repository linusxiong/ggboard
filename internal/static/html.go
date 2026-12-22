package static

import (
	"bytes"
	"encoding/json"
	"html"
	"slices"
	"strings"

	nethtml "golang.org/x/net/html"
)

// Attributes of the build's markup that rewriteHTML looks for.
const (
	// brandMarkAttr marks the built-in logo <svg> (web/src/components/Logo.tsx); the element right after it is the <span>
	// with the site name.
	brandMarkAttr = "data-brand-mark"
	// slotAttr names a text an administrator can replace; the element contains only that text.
	slotAttr = "data-slot"
)

// BootID is the id of the <script type="application/json"> with the boot payload.
const BootID = "gg-data"

// bootScript returns the boot payload element: {"config": …, "plans": …}, both as the guest API answers them. "" without
// a config; without plans the page asks for them itself.
func bootScript(config, plans []byte) string {
	if config == nil {
		return ""
	}
	var b bytes.Buffer
	b.WriteString(`<script type="application/json" id="` + BootID + `">{"config":`)
	// encoding/json already escapes <, >, &, U+2028 and U+2029; a payload that ends its own <script> would be an
	// injection, so this does not rely on the encoder of the caller.
	json.HTMLEscape(&b, config)
	if plans != nil {
		b.WriteString(`,"plans":`)
		json.HTMLEscape(&b, plans)
	}
	b.WriteString("}</script>")
	return b.String()
}

type htmlToken struct {
	nethtml.Token
	raw string
}

// rewriteHTML puts s and the boot payload into an HTML document of the build (docs/BRANDING.md §5). Only the tokens it
// has to change are written anew; the rest of the document is copied, with the site's name for every BuildBrand. The
// administrator's texts are written into the result and never searched, so nothing in them is mistaken for a slot.
func rewriteHTML(doc []byte, s Site, boot string) []byte {
	toks := tokenize(doc)
	var out strings.Builder
	out.Grow(len(doc) + len(boot) + 1024)
	name := html.EscapeString(s.Name)
	build := func(raw string) { out.WriteString(strings.ReplaceAll(raw, BuildBrand, name)) }

	lastBody := -1
	for i, t := range toks {
		if t.Type == nethtml.EndTagToken && t.Data == "body" {
			lastBody = i
		}
	}
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if t.Type == nethtml.EndTagToken {
			switch {
			case t.Data == "head":
				out.WriteString(brandMetas(s))
			case i == lastBody:
				out.WriteString(boot)
			}
		}
		if t.Type != nethtml.StartTagToken && t.Type != nethtml.SelfClosingTagToken {
			build(t.raw)
			continue
		}
		switch t.Data {
		case "html":
			setAttr(&t.Token, "data-accent", s.Accent)
			setAttr(&t.Token, "data-hero-effect", s.HeroEffect)
			build(startTag(t.Token))
			continue
		case "meta":
			if s.Description != "" && (attr(t.Token, "name") == "description" || attr(t.Token, "property") == "og:description") {
				setAttr(&t.Token, "content", s.Description)
				out.WriteString(startTag(t.Token))
				continue
			}
		case "link":
			if s.Favicon.URL != "" && setIcon(&t.Token, s.Favicon) {
				out.WriteString(startTag(t.Token))
				continue
			}
		case "svg":
			if end := elementEnd(toks, i); s.Logo != "" && end >= 0 && hasAttr(t.Token, brandMarkAttr) {
				out.WriteString(logoTags(s))
				i = end
				// The name next to a word mark is only for screen readers, as in Logo.tsx.
				if s.WordMark && i+1 < len(toks) && toks[i+1].Type == nethtml.StartTagToken && toks[i+1].Data == "span" {
					i++
					setAttr(&toks[i].Token, "class", "sr-only")
					build(startTag(toks[i].Token))
				}
				continue
			}
		}
		build(t.raw)
		if text := s.Slots[attr(t.Token, slotAttr)]; text != "" && t.Type == nethtml.StartTagToken {
			if end := elementEnd(toks, i); end >= 0 && end <= i+2 && (end == i+1 || toks[i+1].Type == nethtml.TextToken) {
				out.WriteString(html.EscapeString(text))
				i = end - 1
			}
		}
	}
	if lastBody < 0 {
		out.WriteString(boot)
	}
	return []byte(out.String())
}

// tokenize splits doc into its tokens; the raw texts together are doc.
func tokenize(doc []byte) []htmlToken {
	z := nethtml.NewTokenizer(bytes.NewReader(doc))
	var toks []htmlToken
	for {
		tt := z.Next()
		raw := string(z.Raw()) // before Token, which reuses the buffer
		if tt == nethtml.ErrorToken {
			if raw != "" {
				toks = append(toks, htmlToken{Token: nethtml.Token{Type: nethtml.CommentToken}, raw: raw})
			}
			return toks
		}
		toks = append(toks, htmlToken{Token: z.Token(), raw: raw})
	}
}

// elementEnd returns the index of the end tag of the element that starts at i (i itself for a self-closing one), or -1.
func elementEnd(toks []htmlToken, i int) int {
	if toks[i].Type == nethtml.SelfClosingTagToken {
		return i
	}
	depth := 0
	for j := i; j < len(toks); j++ {
		if toks[j].Data != toks[i].Data {
			continue
		}
		switch toks[j].Type {
		case nethtml.StartTagToken:
			depth++
		case nethtml.EndTagToken:
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return -1
}

func attr(t nethtml.Token, key string) string {
	for _, a := range t.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasAttr(t nethtml.Token, key string) bool {
	return slices.ContainsFunc(t.Attr, func(a nethtml.Attribute) bool { return a.Key == key })
}

// setAttr sets an attribute, or removes it when val is "".
func setAttr(t *nethtml.Token, key, val string) {
	i := slices.IndexFunc(t.Attr, func(a nethtml.Attribute) bool { return a.Key == key })
	switch {
	case val == "" && i >= 0:
		t.Attr = slices.Delete(t.Attr, i, i+1)
	case val == "":
	case i >= 0:
		t.Attr[i].Val = val
	default:
		t.Attr = append(t.Attr, nethtml.Attribute{Key: key, Val: val})
	}
}

// startTag writes a start tag; attribute values are quoted and escaped.
func startTag(t nethtml.Token) string {
	t.Type = nethtml.StartTagToken
	return t.String()
}

// setIcon points <link rel="icon"> and <link rel="apple-touch-icon"> to ic and reports whether t is one of them.
func setIcon(t *nethtml.Token, ic Icon) bool {
	rel := strings.Fields(strings.ToLower(attr(*t, "rel")))
	tab := slices.Contains(rel, "icon")
	if !tab && !slices.Contains(rel, "apple-touch-icon") {
		return false
	}
	setAttr(t, "href", ic.URL)
	setAttr(t, "sizes", "") // of the built-in file
	if tab {
		setAttr(t, "type", ic.ContentType)
	}
	return true
}

// brandMetas are the logo settings web/src/stores/site.ts starts from, before the end of <head>.
func brandMetas(s Site) string {
	if s.Logo == "" {
		return ""
	}
	meta := func(name, content string) string {
		return `<meta name="` + name + `" content="` + html.EscapeString(content) + `">` + "\n  "
	}
	out := meta("gg-logo", s.Logo)
	if s.LogoDark != "" {
		out += meta("gg-logo-dark", s.LogoDark)
	}
	if s.WordMark {
		out += meta("gg-logo-display", "image")
	}
	return out
}

// logoTags is the custom logo of web/src/components/Logo.tsx; keep the two in step. The class brand-logo-light or
// brand-logo-dark hides one of two images, depending on the appearance.
func logoTags(s Site) string {
	size, class := `width="28" height="28"`, "size-7 shrink-0 object-contain"
	if s.WordMark {
		size, class = `height="28"`, "h-7 w-auto max-w-40 shrink-0 object-contain"
	}
	img := func(src, more, class string) string {
		return `<img src="` + html.EscapeString(src) + `" ` + size + ` alt="" decoding="async"` + more + ` class="` + class + `">`
	}
	if s.LogoDark == "" {
		return img(s.Logo, "", class)
	}
	return img(s.Logo, "", class+" brand-logo-light") + img(s.LogoDark, ` loading="lazy"`, class+" brand-logo-dark")
}
