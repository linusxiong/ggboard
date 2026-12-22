package siteasset

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/linusxiong/ggboard/internal/httpx"
)

// An SVG is a document that can run scripts and load other files. As an <img> it does neither, and /brand/ answers with
// a Content-Security-Policy that forbids both when the file is opened directly; a file that contains such parts is
// refused all the same, so nothing depends on every later use of the file repeating those headers.

const (
	nsSVG   = "http://www.w3.org/2000/svg"
	nsXHTML = "http://www.w3.org/1999/xhtml"
)

func looksLikeXML(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\ufeff")), " \t\r\n"), []byte("<"))
}

var (
	errSVGInvalid  = httpx.FieldError("file", "is not a valid SVG document")
	errSVGDoctype  = httpx.FieldError("file", "SVG must not contain a DOCTYPE or entities")
	errSVGScript   = httpx.FieldError("file", "SVG must not contain scripts, event handlers or embedded pages")
	errSVGExternal = httpx.FieldError("file", "SVG must not refer to other files")
)

// Elements that run code or embed another document. The names are compared without namespace and case.
var svgForbidden = map[string]bool{
	"script": true, "handler": true, "listener": true, "foreignobject": true, "iframe": true, "object": true, "embed": true,
	"audio": true, "video": true, "canvas": true,
}

// inspectSVG checks an SVG and returns its size in pixels (0 = unknown).
func inspectSVG(data []byte) (w, h int, err error) {
	dec := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	depth, roots, style := 0, 0, 0 // style: depth of the open <style>, 0 = none
	var css strings.Builder
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, 0, errSVGInvalid // also an undeclared entity and an encoding other than UTF-8
		}
		switch t := tok.(type) {
		case xml.Directive:
			return 0, 0, errSVGDoctype
		case xml.ProcInst:
			switch t.Target {
			case "xml":
			case "xml-stylesheet": // loads a file
				return 0, 0, errSVGExternal
			default:
				return 0, 0, errSVGInvalid
			}
		case xml.StartElement:
			if depth == 0 {
				if roots++; roots > 1 || t.Name.Local != "svg" || t.Name.Space != nsSVG {
					return 0, 0, errSVGInvalid
				}
				w, h = svgSize(t.Attr)
			}
			depth++
			name := strings.ToLower(t.Name.Local)
			if svgForbidden[name] || t.Name.Space == nsXHTML {
				return 0, 0, errSVGScript
			}
			if name == "style" && style == 0 {
				style = depth
				css.Reset()
			}
			for _, a := range t.Attr {
				if err := checkSVGAttr(a); err != nil {
					return 0, 0, err
				}
			}
		case xml.EndElement:
			if style == depth {
				if cssLoads(css.String()) {
					return 0, 0, errSVGExternal
				}
				style = 0
			}
			depth--
		case xml.CharData:
			if style > 0 {
				css.Write(t)
			} else if depth == 0 && len(bytes.TrimSpace(t)) > 0 {
				return 0, 0, errSVGInvalid
			}
		}
	}
	if roots != 1 || depth != 0 {
		return 0, 0, errSVGInvalid
	}
	return w, h, nil
}

func checkSVGAttr(a xml.Attr) error {
	name := strings.ToLower(a.Name.Local)
	value := strings.TrimSpace(a.Value)
	switch {
	case a.Name.Space == "xmlns" || a.Name.Space == "" && name == "xmlns": // a namespace name is not a link
		return nil
	case strings.HasPrefix(name, "on"):
		return errSVGScript
	case name == "attributename": // <set attributeName="href" to="javascript:..."/>
		target := strings.ToLower(value)
		if i := strings.LastIndexByte(target, ':'); i >= 0 {
			target = target[i+1:]
		}
		if target == "href" || strings.HasPrefix(target, "on") {
			return errSVGScript
		}
	case name == "href" || name == "src":
		if !localRef(value) {
			return errSVGExternal
		}
	case name == "base": // xml:base would turn #fragments into references to another file
		return errSVGExternal
	case cssLoads(value): // style, and presentation attributes such as fill="url(#gradient)"
		return errSVGExternal
	}
	return nil
}

// localRef reports whether a link stays inside the file: empty, #fragment, or an embedded raster image.
func localRef(v string) bool {
	if v == "" || strings.HasPrefix(v, "#") {
		return true
	}
	return dataImage.MatchString(v)
}

var (
	dataImage = regexp.MustCompile(`(?i)^data:image/(png|jpeg|jpg|gif|webp)[;,]`)
	cssURL    = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)"']*))\s*\)`)
	// @import and image-set() take a URL as a plain string, src() is the newer url().
	cssOther = regexp.MustCompile(`(?i)@import|image-set\s*\(|\bsrc\s*\(|\bimage\s*\(`)
)

// cssLoads reports whether a style can load something from outside the file. A backslash could hide such a reference
// (u\72l) and has no other use in an SVG's styles, so it counts too.
func cssLoads(css string) bool {
	if !strings.ContainsAny(css, `(@\`) {
		return false
	}
	if strings.Contains(css, `\`) || cssOther.MatchString(css) {
		return true
	}
	rest := cssURL.ReplaceAllStringFunc(css, func(m string) string {
		g := cssURL.FindStringSubmatch(m)
		if localRef(strings.TrimSpace(g[1] + g[2] + g[3])) {
			return ""
		}
		return m
	})
	return strings.Contains(strings.ToLower(rest), "url(")
}

// svgSize returns the size the root element declares: width and height in px, else the viewBox. 0 = unknown.
func svgSize(attrs []xml.Attr) (w, h int) {
	val := func(name string) string {
		for _, a := range attrs {
			if a.Name.Space == "" && a.Name.Local == name {
				return strings.TrimSpace(a.Value)
			}
		}
		return ""
	}
	px := func(s string) int {
		f, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, "px")), 64)
		if err != nil || !(f >= 0.5 && f <= 1e6) {
			return 0
		}
		return int(math.Round(f))
	}
	if w, h = px(val("width")), px(val("height")); w > 0 && h > 0 {
		return w, h
	}
	box := strings.FieldsFunc(val("viewBox"), func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' })
	if len(box) != 4 {
		return 0, 0
	}
	if w, h = px(box[2]), px(box[3]); w > 0 && h > 0 {
		return w, h
	}
	return 0, 0
}
