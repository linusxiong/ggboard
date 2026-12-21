package siteasset

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg" // image.DecodeConfig
	_ "image/png"  // image.DecodeConfig

	"github.com/linusxiong/ggboard/internal/httpx"
)

// Content types of the accepted formats.
const (
	typePNG  = "image/png"
	typeJPEG = "image/jpeg"
	typeWebP = "image/webp"
	typeICO  = "image/x-icon"
	typeSVG  = "image/svg+xml"
)

// Image is what Inspect found out about a file.
type Image struct {
	ContentType, Ext string
	Width, Height    int // 0 = unknown
}

// Inspect decides the format of an image from its bytes and reads its size from the header; the picture itself is never
// decoded. The errors are field errors on "file".
func Inspect(data []byte) (Image, error) {
	var img Image
	ok := false
	switch {
	case len(data) == 0:
		return Image{}, httpx.FieldError("file", "is required")
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		img = Image{ContentType: typePNG, Ext: "png"}
		img.Width, img.Height, ok = decodeConfig(data, "png")
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		img = Image{ContentType: typeJPEG, Ext: "jpg"}
		img.Width, img.Height, ok = decodeConfig(data, "jpeg")
	case len(data) >= 16 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		img = Image{ContentType: typeWebP, Ext: "webp"}
		img.Width, img.Height, ok = webpSize(data)
	case bytes.HasPrefix(data, []byte{0, 0, 1, 0}):
		img = Image{ContentType: typeICO, Ext: "ico"}
		img.Width, img.Height, ok = icoSize(data)
	case looksLikeXML(data):
		w, h, err := inspectSVG(data)
		if err != nil {
			return Image{}, err
		}
		return Image{ContentType: typeSVG, Ext: "svg", Width: w, Height: h}, nil
	default:
		return Image{}, httpx.FieldError("file", "must be a PNG, JPEG, WebP, ICO or SVG image")
	}
	if !ok || img.Width <= 0 || img.Height <= 0 {
		return Image{}, httpx.FieldError("file", "is a damaged image")
	}
	if img.Width > maxPixels || img.Height > maxPixels {
		return Image{}, httpx.FieldError("file", "must be at most 4096 pixels wide and high")
	}
	return img, nil
}

func decodeConfig(data []byte, format string) (w, h int, ok bool) {
	cfg, got, err := image.DecodeConfig(bytes.NewReader(data))
	return cfg.Width, cfg.Height, err == nil && got == format
}

// webpSize reads the canvas size from the first chunk of a WebP file (RFC 9649).
func webpSize(b []byte) (w, h int, ok bool) {
	c := b[min(20, len(b)):] // payload of the first chunk
	if len(c) < 5 || int64(binary.LittleEndian.Uint32(b[4:])) > int64(len(b))-8+1 {
		return 0, 0, false // cut short (some encoders leave out the last padding byte)
	}
	kind := string(b[12:16])
	if kind == "VP8L" { // lossless: signature, then 14 bits each, minus one
		n := binary.LittleEndian.Uint32(c[1:])
		return 1 + int(n&0x3fff), 1 + int((n>>14)&0x3fff), c[0] == 0x2f
	}
	if len(c) < 10 {
		return 0, 0, false
	}
	switch kind {
	case "VP8X": // extended: 24 bits each, minus one
		return 1 + (int(c[4]) | int(c[5])<<8 | int(c[6])<<16), 1 + (int(c[7]) | int(c[8])<<8 | int(c[9])<<16), true
	case "VP8 ": // lossy: frame tag, start code, then 14 bits each (the two bits above are the scale)
		return int(binary.LittleEndian.Uint16(c[6:]) & 0x3fff), int(binary.LittleEndian.Uint16(c[8:]) & 0x3fff),
			bytes.Equal(c[3:6], []byte{0x9d, 0x01, 0x2a})
	}
	return 0, 0, false
}

// icoSize returns the largest picture of an ICO file; every directory entry must point into the file.
func icoSize(b []byte) (w, h int, ok bool) {
	const header, entry = 6, 16
	if len(b) < header {
		return 0, 0, false
	}
	n := int(binary.LittleEndian.Uint16(b[4:]))
	if n == 0 || len(b) < header+n*entry {
		return 0, 0, false
	}
	for i := range n {
		e := b[header+i*entry:]
		size, offset := int64(binary.LittleEndian.Uint32(e[8:])), int64(binary.LittleEndian.Uint32(e[12:]))
		if size == 0 || offset < int64(header+n*entry) || offset+size > int64(len(b)) {
			return 0, 0, false
		}
		ew, eh := int(e[0]), int(e[1])
		if ew == 0 { // 0 means 256
			ew = 256
		}
		if eh == 0 {
			eh = 256
		}
		if ew*eh > w*h {
			w, h = ew, eh
		}
	}
	return w, h, true
}
