package siteasset

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/httpx"
)

func encodePNG(t testing.TB, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// hugePNG is a valid header that declares w × h pixels in a file of a few bytes.
func hugePNG(w, h uint32) []byte {
	ihdr := append([]byte("IHDR"), make([]byte, 13)...)
	binary.BigEndian.PutUint32(ihdr[4:], w)
	binary.BigEndian.PutUint32(ihdr[8:], h)
	ihdr[12], ihdr[13] = 8, 0
	out := append([]byte("\x89PNG\r\n\x1a\n"), 0, 0, 0, 13)
	out = append(out, ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
}

func ico(dims ...[2]byte) []byte {
	out := []byte{0, 0, 1, 0, byte(len(dims)), 0}
	offset := uint32(6 + 16*len(dims))
	for _, d := range dims {
		out = append(out, d[0], d[1], 0, 0, 1, 0, 32, 0)
		out = binary.LittleEndian.AppendUint32(out, 4)
		out = binary.LittleEndian.AppendUint32(out, offset)
		offset += 4
	}
	return append(out, make([]byte, 4*len(dims))...)
}

func webp(kind string, payload []byte) []byte {
	body := append([]byte("WEBP"+kind), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(body[8:], uint32(len(payload)))
	body = append(body, payload...)
	return append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...)
}

func unb64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestInspectAcceptsImages(t *testing.T) {
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	svg := func(attrs string) []byte { return []byte(`<svg xmlns="http://www.w3.org/2000/svg" ` + attrs + `/>`) }
	for _, tc := range []struct {
		name string
		data []byte
		want Image
	}{
		{"png", encodePNG(t, 64, 32), Image{typePNG, "png", 64, 32}},
		{"png at the limit", hugePNG(maxPixels, maxPixels), Image{typePNG, "png", maxPixels, maxPixels}},
		{"jpeg", jpg.Bytes(), Image{typeJPEG, "jpg", 40, 30}},
		// Real files: libwebp's 1x1 lossy and lossless images.
		{"webp lossy", unb64(t, "UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA="), Image{typeWebP, "webp", 1, 1}},
		{"webp lossless", unb64(t, "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="), Image{typeWebP, "webp", 1, 1}},
		{"webp extended", webp("VP8X", []byte{0x10, 0, 0, 0, 0xff, 0x01, 0, 0x2b, 0x01, 0}), Image{typeWebP, "webp", 512, 300}},
		{"ico", ico([2]byte{16, 16}, [2]byte{0, 0}, [2]byte{48, 48}), Image{typeICO, "ico", 256, 256}},
		{"svg with a size", svg(`width="120px" height="40"`), Image{typeSVG, "svg", 120, 40}},
		{"svg with a viewBox", svg(`viewBox="0 0 24.4 12"`), Image{typeSVG, "svg", 24, 12}},
		{"svg in percent", svg(`width="100%" height="100%"`), Image{typeSVG, "svg", 0, 0}},
		{"svg from an editor", []byte("\ufeff<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"no\"?>\n<!-- Inkscape -->\n" +
			`<svg:svg xmlns:svg="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"
 xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape" xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd" viewBox="0,0,10,10" inkscape:version="1.3">
<sodipodi:namedview inkscape:zoom="1"/>
<svg:style><![CDATA[ .a{fill:url(#g)} @media (prefers-color-scheme: dark){.a{fill:#fff}} ]]></svg:style>
<svg:defs><svg:linearGradient id="g"/><svg:linearGradient id="h" xlink:href="#g"/></svg:defs>
<svg:path class="a" style="fill:url( '#g' );filter:url(#f)" transform="translate(1,2)" d="M0 0"/>
<svg:image xlink:href="data:image/png;base64,AAAA"/><svg:use href="#g"/>
<svg:animate attributeName="opacity" values="0;1"/><svg:title>Only a logo &amp; more</svg:title></svg:svg>` + "\n"), Image{typeSVG, "svg", 10, 10}},
	} {
		if got, err := Inspect(tc.data); err != nil || got != tc.want {
			t.Errorf("%s: %+v %v, want %+v", tc.name, got, err, tc.want)
		}
	}
}

func TestInspectRefuses(t *testing.T) {
	svg := func(attrs, inner string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" ` + attrs + `>` + inner + `</svg>`
	}
	const (
		format   = "must be a PNG, JPEG, WebP, ICO or SVG image"
		damaged  = "is a damaged image"
		large    = "must be at most 4096 pixels wide and high"
		invalid  = "is not a valid SVG document"
		doctype  = "SVG must not contain a DOCTYPE or entities"
		script   = "SVG must not contain scripts, event handlers or embedded pages"
		external = "SVG must not refer to other files"
	)
	png := encodePNG(t, 8, 8)
	badOffset := ico([2]byte{16, 16})
	badOffset[18] = 0xff
	for _, tc := range []struct{ name, data, want string }{
		{"nothing", "", "is required"},
		{"text", "hello", format},
		{"gif", "GIF89a\x01\x00\x01\x00", format},
		{"pdf", "%PDF-1.7", format},
		{"png cut short", string(png[:20]), damaged},
		{"png bomb", string(hugePNG(30000, 30000)), large},
		{"jpeg without a frame", "\xff\xd8\xff\xe0\x00\x10JFIF", damaged},
		{"webp cut short", "RIFF\xff\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00", damaged},
		{"webp of an unknown kind", string(webp("ABCD", make([]byte, 20))), damaged},
		{"webp too large", string(webp("VP8X", []byte{0, 0, 0, 0, 0xff, 0xff, 0xff, 0, 0, 0})), large},
		{"ico without pictures", "\x00\x00\x01\x00\x00\x00", damaged},
		{"ico that points outside", string(badOffset), damaged},

		{"html", `<!DOCTYPE html><html><body></body></html>`, doctype},
		{"html without a doctype", `<html xmlns="http://www.w3.org/1999/xhtml"/>`, invalid},
		{"svg without its namespace", `<svg width="1" height="1"/>`, invalid},
		{"not closed", `<svg xmlns="http://www.w3.org/2000/svg">`, invalid},
		{"text after the root", svg("", "") + "x", invalid},
		{"two roots", svg("", "") + svg("", ""), invalid},
		{"another encoding", `<?xml version="1.0" encoding="UTF-7"?>` + svg("", ""), invalid},
		{"php", `<?php echo 1 ?>` + svg("", ""), invalid},
		{"doctype", `<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">` + svg("", ""), doctype},
		{"entity bomb", `<!DOCTYPE svg [<!ENTITY a "aaaa"><!ENTITY b "&a;&a;">]>` + svg("", "<text>&b;</text>"), doctype},
		{"undeclared entity", svg("", "<text>&nbsp;</text>"), invalid},

		{"script", svg("", "<script>alert(1)</script>"), script},
		{"script in capitals", svg("", "<SCRIPT/>"), script},
		{"script with a prefix", `<svg xmlns="http://www.w3.org/2000/svg" xmlns:s="http://www.w3.org/2000/svg"><s:script/></svg>`, script},
		{"xhtml", svg("", `<b xmlns="http://www.w3.org/1999/xhtml"/>`), script},
		{"foreignObject", svg("", "<foreignObject/>"), script},
		{"iframe", svg("", "<iframe/>"), script},
		{"onload", svg(`onload="alert(1)"`, ""), script},
		{"handler in capitals", svg("", `<g ONCLICK="x"/>`), script},
		{"animated link", svg("", `<a><set attributeName="xlink:href" to="javascript:alert(1)"/></a>`), script},
		{"animated handler", svg("", `<set attributeName="onclick" to="alert(1)"/>`), script},

		{"image", svg("", `<image href="https://example.com/x.png"/>`), external},
		{"xlink", svg("", `<image xlink:href="//example.com/x.png"/>`), external},
		{"relative", svg("", `<use href="other.svg#a"/>`), external},
		{"javascript link", svg("", `<a href="javascript:alert(1)"/>`), external},
		{"svg in a data URI", svg("", `<image href="data:image/svg+xml;base64,AA=="/>`), external},
		{"html in a data URI", svg("", `<a href="data:text/html,x"/>`), external},
		{"xml:base", svg(`xml:base="https://example.com/"`, ""), external},
		{"fill", svg("", `<g fill="url(https://example.com/x.svg#a)"/>`), external},
		{"style attribute", svg("", `<g style="background:URL( &quot;https://example.com/x&quot; )"/>`), external},
		{"unclosed url", svg("", `<g style="fill:url(https://example.com/x"/>`), external},
		{"escaped url", svg("", `<g style="fill:u\72l(https://example.com/x)"/>`), external},
		{"local and external", svg("", `<g style="fill:url(#a);mask:url(//example.com/x)"/>`), external},
		{"style element", svg("", `<style>a{fill:url(x.svg)}</style>`), external},
		{"style element in pieces", svg("", `<style>a{fill:u<!-- -->rl(x.svg)}</style>`), external},
		{"import", svg("", `<style><![CDATA[@import "https://example.com/x.css";]]></style>`), external},
		{"font", svg("", `<style>@font-face{font-family:a;src:url(https://example.com/a.woff2)}</style>`), external},
		{"image-set", svg("", `<style>a{background:image-set("https://example.com/x.png" 1x)}</style>`), external},
		{"stylesheet instruction", `<?xml-stylesheet href="https://example.com/x.css"?>` + svg("", ""), external},
	} {
		img, err := Inspect([]byte(tc.data))
		if err == nil {
			t.Errorf("%s: accepted as %+v", tc.name, img)
			continue
		}
		e := httpx.AsError(err)
		if e.Status != 400 || strings.Join(e.Errors["file"], "|") != tc.want {
			t.Errorf("%s: %d %v, want %q", tc.name, e.Status, e.Errors, tc.want)
		}
	}
}
