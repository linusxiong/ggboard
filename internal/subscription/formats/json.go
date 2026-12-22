package formats

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// jobj is an ordered JSON object (sing-box configs and vmess share links read better with a fixed key order).
// nil values are skipped.
type jobj []kv

func (o *jobj) set(k string, v any) { *o = append(*o, kv{k, v}) }

func (o *jobj) setStr(k, v string) {
	if v != "" {
		*o = append(*o, kv{k, v})
	}
}

func (o *jobj) setTrue(k string, v bool) {
	if v {
		*o = append(*o, kv{k, true})
	}
}

// MarshalJSON writes the object in insertion order without HTML escaping.
func (o jobj) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	if err := writeJSON(&buf, o, compact); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// marshalIndent renders o with two-space indentation and a trailing newline.
func marshalIndent(o jobj) ([]byte, error) {
	var buf bytes.Buffer
	buf.Grow(64 << 10)
	if err := writeJSON(&buf, o, 0); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// compact is the indent of writeJSON that writes everything on one line.
const compact = -1

// writeJSON writes v the way encoding/json does without HTML escaping: on one line (indent == compact), or indented
// like json.Indent with two spaces, indent being the column of v's closing bracket.
func writeJSON(buf *bytes.Buffer, v any, indent int) error {
	switch x := v.(type) {
	case jobj:
		return x.write(buf, indent)
	case []jobj:
		return writeArray(buf, x, indent)
	case []any:
		return writeArray(buf, x, indent)
	case []string:
		if x != nil { // null otherwise
			return writeArray(buf, x, indent)
		}
	case string:
		if jsonLiteral(x) {
			buf.WriteByte('"')
			buf.WriteString(x)
			buf.WriteByte('"')
			return nil
		}
	case int:
		buf.Write(strconv.AppendInt(buf.AvailableBuffer(), int64(x), 10))
		return nil
	case bool:
		buf.Write(strconv.AppendBool(buf.AvailableBuffer(), x))
		return nil
	}
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if indent != compact {
		enc.SetIndent(strings.Repeat(" ", indent), "  ")
	}
	if err := enc.Encode(v); err != nil {
		return err
	}
	buf.Truncate(buf.Len() - 1) // Encode appends a newline
	return nil
}

func (o jobj) write(buf *bytes.Buffer, indent int) error {
	inner := indent
	if indent != compact {
		inner += 2
	}
	buf.WriteByte('{')
	first := true
	for _, e := range o {
		if e.v == nil {
			continue
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		newline(buf, inner)
		if err := writeJSON(buf, e.k, compact); err != nil {
			return err
		}
		buf.WriteByte(':')
		if indent != compact {
			buf.WriteByte(' ')
		}
		if err := writeJSON(buf, e.v, inner); err != nil {
			return err
		}
	}
	if !first {
		newline(buf, indent)
	}
	buf.WriteByte('}')
	return nil
}

func writeArray[T any](buf *bytes.Buffer, items []T, indent int) error {
	inner := indent
	if indent != compact {
		inner += 2
	}
	buf.WriteByte('[')
	for i, e := range items {
		if i > 0 {
			buf.WriteByte(',')
		}
		newline(buf, inner)
		if err := writeJSON(buf, e, inner); err != nil {
			return err
		}
	}
	if len(items) > 0 {
		newline(buf, indent)
	}
	buf.WriteByte(']')
	return nil
}

func newline(buf *bytes.Buffer, indent int) {
	if indent != compact {
		buf.WriteByte('\n')
		pad(buf, indent)
	}
}

// jsonLiteral reports whether s stands in a JSON string as it is.
func jsonLiteral(s string) bool {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if c < 0x20 || c == 0x7f || c == '"' || c == '\\' {
				return false
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError || r == '\u2028' || r == '\u2029' {
			return false
		}
		i += size
	}
	return true
}
