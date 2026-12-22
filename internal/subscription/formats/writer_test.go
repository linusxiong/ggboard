package formats

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func yamlScalar(s string) string {
	var b bytes.Buffer
	writeString(&b, s)
	return b.String()
}

func dquote(s string) string {
	var b bytes.Buffer
	writeQuoted(&b, s)
	return b.String()
}

// referenceScalar is the first, straightforward version of writeString.
func referenceScalar(s string) string {
	plain := s != ""
	switch strings.ToLower(s) {
	case "true", "false", "yes", "no", "on", "off", "null", "y", "n", "~":
		plain = false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
		if i == 0 && !letter && c != '_' && c != '/' || !letter && !(c >= '0' && c <= '9') && !strings.ContainsRune("_./-,+", rune(c)) {
			plain = false
		}
	}
	if plain {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == 0x2028 || r == 0x2029 || r == 0xfeff ||
			r == 0xfffe || r == 0xffff || r == utf8.RuneError:
			h := strconv.FormatInt(int64(r), 16)
			b.WriteString(`\u` + strings.Repeat("0", 4-len(h)) + h)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// FuzzScalars compares the scalar writers with the reference (YAML) and encoding/json (JSON).
func FuzzScalars(f *testing.F) {
	for _, s := range []string{"", "auto", "true", "False", "NULL", "yes", "falsey", "~", "443", "/ws", "a,b", "a b", "香港 🇭🇰 01", "a\"b\\c", "\x00\x1f\x7f\u0080\u009f\u00a0",
		"\u2028\u2029\ufeff\ufffe\uffff\ufffd", "\xff\xfe", "x\xe4\xb8", "\t\r\n", "<&>"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := yamlScalar(s), referenceScalar(s); got != want {
			t.Errorf("YAML %q: %s, want %s", s, got, want)
		}
		var got, want bytes.Buffer
		if err := writeJSON(&got, s, compact); err != nil {
			t.Fatal(err)
		}
		enc := json.NewEncoder(&want)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(s); err != nil {
			t.Fatal(err)
		}
		if got.String()+"\n" != want.String() {
			t.Errorf("JSON %q: %s, want %s", s, got.String(), want.String())
		}
	})
}

// An indented object is what json.Indent makes of the one-line form, and the one-line form is encoding/json's.
func TestJSONWriterAgreesWithEncodingJSON(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	words := []string{"", "tag", "香港 🇭🇰", "a\"b", "<&>", "\u2028", "x\x01", "\xff"}
	word := func() string { return words[r.IntN(len(words))] }
	var value func(depth int) (ours, plain any)
	object := func(depth int) (jobj, json.RawMessage) {
		o, raw := jobj{}, "{"
		for i := range r.IntN(5) {
			k := word() + strconv.Itoa(i)
			v, p := value(depth + 1)
			o.set(k, v)
			if v == nil {
				continue
			}
			if raw != "{" {
				raw += ","
			}
			raw += string(encode(t, k)) + ":" + string(encode(t, p))
		}
		return o, json.RawMessage(raw + "}")
	}
	value = func(depth int) (any, any) {
		n := 9
		if depth > 4 {
			n = 6
		}
		switch r.IntN(n) {
		case 0:
			s := word()
			return s, s
		case 1:
			i := r.IntN(100000) - 50000
			return i, i
		case 2:
			return true, true
		case 3:
			return nil, nil
		case 4:
			l := [][]string{nil, {}, {word()}, {word(), word()}}[r.IntN(4)]
			return l, l
		case 5:
			m := map[string]any{"b": 1, "a": []int{1, 2}, "c": map[string]string{}}
			return m, m
		case 6:
			return object(depth)
		case 7:
			ours, plain := []jobj{}, []json.RawMessage{}
			for range r.IntN(3) {
				o, p := object(depth + 1)
				ours, plain = append(ours, o), append(plain, p)
			}
			return ours, plain
		default:
			ours, plain := []any{}, []any{}
			for range r.IntN(3) {
				o, p := value(depth + 1)
				ours, plain = append(ours, o), append(plain, p)
			}
			return ours, plain
		}
	}
	for range 2000 {
		o, want := object(0)
		got, err := o.MarshalJSON()
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s\nwant %s (%v)", got, want, err)
		}
		var indented bytes.Buffer
		if err := json.Indent(&indented, want, "", "  "); err != nil {
			t.Fatal(err)
		}
		got, err = marshalIndent(o)
		if err != nil || string(got) != indented.String()+"\n" {
			t.Fatalf("%s\nwant %s (%v)", got, indented.String(), err)
		}
	}
}

func encode(t *testing.T, v any) []byte {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
