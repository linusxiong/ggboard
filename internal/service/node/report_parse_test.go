package nodesvc

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// The parsers below are the original two-pass ones (raw values first, then each entry): the reference the streaming
// parsers must agree with on every input.

func referenceUniProxyPush(body []byte) (map[uint64]Traffic, error) {
	out := map[uint64]Traffic{}
	if isEmptyArray(body) {
		return out, nil
	}
	if topLevel(body) != '{' {
		return nil, ErrBadReport
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, ErrBadReport
	}
	for k, v := range m {
		uid, ok := ParseUserID(k)
		if !ok {
			continue
		}
		var pair []json.RawMessage
		if json.Unmarshal(v, &pair) != nil || len(pair) != 2 {
			continue
		}
		up, ok1 := parseCount(pair[0])
		down, ok2 := parseCount(pair[1])
		if ok1 && ok2 {
			out[uid] = Traffic{Up: up, Down: down}
		}
	}
	return out, nil
}

func referenceSogaTraffic(body []byte) (map[uint64]Traffic, error) {
	out := map[uint64]Traffic{}
	items, err := sogaArray(body)
	if err != nil {
		return nil, err
	}
	for _, raw := range items {
		var e struct {
			ID json.RawMessage `json:"id"`
			U  json.RawMessage `json:"u"`
			D  json.RawMessage `json:"d"`
		}
		if json.Unmarshal(raw, &e) != nil {
			continue
		}
		uid, ok := parseID(e.ID)
		if !ok {
			continue
		}
		up, down := int64(0), int64(0)
		if e.U != nil {
			if up, ok = parseCount(e.U); !ok {
				continue
			}
		}
		if e.D != nil {
			if down, ok = parseCount(e.D); !ok {
				continue
			}
		}
		t := out[uid]
		t.Up = satAdd(t.Up, up)
		t.Down = satAdd(t.Down, down)
		out[uid] = t
	}
	return out, nil
}

func sameParse(t *testing.T, name string, body []byte, got, want map[uint64]Traffic, gotErr, wantErr error) {
	t.Helper()
	if !errors.Is(gotErr, wantErr) || (gotErr == nil) != (wantErr == nil) {
		t.Fatalf("%s(%q): err = %v, want %v", name, body, gotErr, wantErr)
	}
	if len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
		t.Fatalf("%s(%q) = %v, want %v", name, body, got, want)
	}
}

// ambiguousKeys reports whether two different spellings of one user id ("1", "01", " 1") occur in a push body: the
// reference picks one of them at random (map order).
func ambiguousKeys(body []byte) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(body, &m) != nil {
		return false
	}
	seen := map[uint64]bool{}
	for k := range m {
		if id, ok := ParseUserID(k); ok {
			if seen[id] {
				return true
			}
			seen[id] = true
		}
	}
	return false
}

func FuzzParseTraffic(f *testing.F) {
	for _, s := range []string{
		`{"1":[1024,4096],"2":[0,512],"0":[1,1],"x":[1,1],"3":[1],"4":[-1,5],"5":["1","2"],"6":[1.9,2.1],"7":[1e3,0],"8":null,"9":[1,2,3]}`,
		`{"1":[1,2],"1":[3,4]}`, `{"1":[1,2],"1":"x"}`, `{"1":[1,2],"1":[1,2,3]}`, `{"1":[[1],2]}`, `{"1":[{"a":[1,2]},2]}`, `{"1":["1,2"]}`,
		`{"1":[1,2]} `, `{"1":[1,2]}x`, `{"1":[1,2]}{}`, `{"1":[1,2],}`, `{"1":[1,2}`, `{"1" [1,2]}`, `{"1":[1 2]}`, `{`, `{}`, `[]`, ` [ ] `, `[1]`,
		"", "null", `"x"`, "{bad", `{"\u0031":[1,2]}`, `{"1\ud800":[1,2]}`, "{\"1\xff\":[1,2]}", `{" 1 ":[1,2]}`, `{"1":[1125899906842624,1125899906842625]}`,
		`{"1":[01,2]}`, `{"1":[1e400,2]}`, `{"1":[null,2]}`, `{"1":[true,2]}`, `{"1":{"a":1}}`, `{"9223372036854775808":[1,2]}`, "\t{\n\"1\" : [ 1 , 2 ] }\r\n",
		`[{"id":1,"u":1024,"d":4096},{"id":1,"u":1,"d":1},{"id":0,"u":5,"d":5},{"id":-2,"u":5,"d":5},{"id":3,"u":-1,"d":5},{"id":4,"d":7},"junk",{"id":"5","u":1,"d":1}]`,
		`[{"ID":1,"U":2,"D":3}]`, `[{"id":1,"u":null}]`, `[{"id":null,"u":1}]`, `[null,{"id":1,"u":1,"d":1}]`, `[[1],{"id":1,"u":1,"d":1},7,true]`,
		`[{"id":1,"id":2,"u":1,"u":2,"d":3}]`, `[{"id":1,"u":1,"d":1}]x`, `[{"id":1,"u":1,"d":1},]`, `[{"id":1.0,"u":1,"d":1}]`, `[{"id":1,"u":1,"d":[1]}]`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		if !ambiguousKeys(body) {
			got, err := ParseUniProxyPush(body)
			want, wantErr := referenceUniProxyPush(body)
			sameParse(t, "ParseUniProxyPush", body, got, want, err, wantErr)
		}
		got, err := ParseSogaTraffic(body)
		want, wantErr := referenceSogaTraffic(body)
		sameParse(t, "ParseSogaTraffic", body, got, want, err, wantErr)
	})
}

// BenchmarkParseReport parses reports of 1,000 users.
func BenchmarkParseReport(b *testing.B) {
	var push, soga strings.Builder
	for i := range 1000 {
		sep := ","
		if i == 0 {
			sep = ""
		}
		fmt.Fprintf(&push, `%s"%d":[%d,%d]`, sep, 10000+i, 123456789+i, 1234567890+i)
		fmt.Fprintf(&soga, `%s{"id":%d,"u":%d,"d":%d}`, sep, 10000+i, 123456789+i, 1234567890+i)
	}
	for _, c := range []struct {
		name, body string
		fn         func([]byte) (map[uint64]Traffic, error)
	}{
		{"uniproxy", "{" + push.String() + "}", ParseUniProxyPush},
		{"uniproxy-reference", "{" + push.String() + "}", referenceUniProxyPush},
		{"soga", "[" + soga.String() + "]", ParseSogaTraffic},
		{"soga-reference", "[" + soga.String() + "]", referenceSogaTraffic},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if m, err := c.fn([]byte(c.body)); err != nil || len(m) != 1000 {
					b.Fatal(len(m), err)
				}
			}
		})
	}
}
