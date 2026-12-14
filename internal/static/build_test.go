package static_test

import (
	"testing"
	"testing/fstest"

	"github.com/linusxiong/ggboard/internal/static"
)

func TestBuildIDFromIndexHTML(t *testing.T) {
	page := func(head string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte("<!doctype html><html><head>\n    " + head + "\n  </head><body></body></html>")}
	}
	cases := []struct {
		name string
		fsys fstest.MapFS
		want string
	}{
		{"meta", fstest.MapFS{"index.html": page(`<meta name="ggboard-build" content="0123456789ab">`)}, "0123456789ab"},
		{"self-closing, content first", fstest.MapFS{"index.html": page(`<meta content="abcdef012345" name="ggboard-build" />`)}, "abcdef012345"},
		{"shell only", fstest.MapFS{"spa.html": page(`<meta name="ggboard-build" content="fedcba987654">`)}, "fedcba987654"},
		{"no meta (dev or older build)", fstest.MapFS{"index.html": page(`<title>GG Bond</title>`)}, ""},
		{"no index", fstest.MapFS{"robots.txt": {Data: []byte("User-agent: *")}}, ""},
		{"upper case", fstest.MapFS{"index.html": page(`<meta name="ggboard-build" content="0123456789AB">`)}, ""},
		{"too long", fstest.MapFS{"index.html": page(`<meta name="ggboard-build" content="0123456789abc">`)}, ""},
		{"header injection", fstest.MapFS{"index.html": page("<meta name=\"ggboard-build\" content=\"0123456789ab\r\nX: y\">")}, ""},
		{"other meta's content", fstest.MapFS{"index.html": page(`<meta name="description" content="0123456789ab"><meta name="ggboard-build">`)}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, err := static.NewHandler(tc.fsys)
			if err != nil {
				t.Fatal(err)
			}
			if got := h.Build(); got != tc.want {
				t.Fatalf("Build() = %q, want %q", got, tc.want)
			}
		})
	}
}
