package formats

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A tiny YAML emitter for the block-style subset Clash configs need: ordered maps, lists and scalars.
// Writing YAML by hand keeps the output deterministic, readable and allocation-light; the tests parse every
// golden file with gopkg.in/yaml.v3.

type kv struct {
	k string
	v any // string, int, int64, bool, ymap, ylist, []string; nil values are skipped
}

// ymap is an ordered YAML mapping.
type ymap []kv

// ylist is a YAML sequence.
type ylist []any

func (m *ymap) set(k string, v any) { *m = append(*m, kv{k, v}) }

// setStr adds k only when v is not empty.
func (m *ymap) setStr(k, v string) {
	if v != "" {
		*m = append(*m, kv{k, v})
	}
}

// setTrue adds k: true only when v is true.
func (m *ymap) setTrue(k string, v bool) {
	if v {
		*m = append(*m, kv{k, true})
	}
}

func writeYAML(b *bytes.Buffer, m ymap) { m.write(b, 0, false) }

const spaces = "                                "

func pad(b *bytes.Buffer, n int) {
	for ; n > len(spaces); n -= len(spaces) {
		b.WriteString(spaces)
	}
	b.WriteString(spaces[:n])
}

// write emits the mapping at indent; when inline is true the first key continues the current line (list item).
func (m ymap) write(b *bytes.Buffer, indent int, inline bool) {
	first := true
	for _, e := range m {
		if e.v == nil {
			continue
		}
		if !(first && inline) {
			pad(b, indent)
		}
		first = false
		writeString(b, e.k)
		b.WriteByte(':')
		writeAfterKey(b, e.v, indent)
	}
	if first && inline {
		b.WriteString("{}\n")
	}
}

func writeAfterKey(b *bytes.Buffer, v any, indent int) {
	switch x := v.(type) {
	case ymap:
		if len(x) == 0 {
			b.WriteString(" {}\n")
			return
		}
		b.WriteByte('\n')
		x.write(b, indent+2, false)
	case ylist:
		if len(x) == 0 {
			b.WriteString(" []\n")
			return
		}
		b.WriteByte('\n')
		x.write(b, indent+2)
	case []string:
		if len(x) == 0 {
			b.WriteString(" []\n")
			return
		}
		b.WriteByte('\n')
		for _, s := range x {
			pad(b, indent+2)
			b.WriteString("- ")
			writeString(b, s)
			b.WriteByte('\n')
		}
	default:
		b.WriteByte(' ')
		writeScalar(b, v)
		b.WriteByte('\n')
	}
}

func (l ylist) write(b *bytes.Buffer, indent int) {
	for _, it := range l {
		pad(b, indent)
		b.WriteString("- ")
		switch x := it.(type) {
		case ymap:
			x.write(b, indent+2, true)
		default:
			writeScalar(b, it)
			b.WriteByte('\n')
		}
	}
}

func writeScalar(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case string:
		writeString(b, x)
	case int:
		writeInt(b, int64(x))
	case int64:
		writeInt(b, x)
	case bool:
		b.WriteString(strconv.FormatBool(x))
	default:
		b.WriteString(`""`)
	}
}

func writeInt(b *bytes.Buffer, n int64) {
	var buf [20]byte
	b.Write(strconv.AppendInt(buf[:0], n, 10))
}

// writeString writes s as a plain scalar when that is unambiguous in block context, otherwise double-quoted.
func writeString(b *bytes.Buffer, s string) {
	if yamlPlainSafe(s) {
		b.WriteString(s)
		return
	}
	writeQuoted(b, s)
}

// plainByte marks the bytes a plain scalar may contain; it must start with a letter, "_" or "/".
var plainByte = func() (t [256]bool) {
	for c := range t {
		t[c] = c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_./-,+", byte(c)) >= 0
	}
	return t
}()

func yamlPlainSafe(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '/') {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !plainByte[s[i]] {
			return false
		}
	}
	if len(s) <= len("false") {
		switch strings.ToLower(s) {
		case "true", "false", "yes", "no", "on", "off", "null", "y", "n":
			return false
		}
	}
	return true
}

// writeQuoted writes s as a double-quoted YAML (and JSON-compatible) string.
func writeQuoted(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	start := 0 // s[start:i] needs no escape
	for i := 0; i < len(s); {
		if c := s[i]; c >= 0x20 && c < 0x7f && c != '"' && c != '\\' {
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0xa0 && r != 0x2028 && r != 0x2029 && r != 0xfeff && r != 0xfffe && r != 0xffff && r != utf8.RuneError {
			i += size
			continue
		}
		b.WriteString(s[start:i])
		i += size
		start = i
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default: // outside YAML's printable set
			b.WriteString(`\u`)
			h := strconv.FormatInt(int64(r), 16)
			b.WriteString("0000"[len(h):])
			b.WriteString(h)
		}
	}
	b.WriteString(s[start:])
	b.WriteByte('"')
}
