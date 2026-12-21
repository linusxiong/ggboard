package mail

import (
	"strings"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/logx"
	"github.com/linusxiong/ggboard/internal/model"
)

// A mail needs an absolute image address: an uploaded logo is prefixed with app_url, and where that is impossible (no
// app_url) or useless (SVG) the header is the site name.
func TestBrandLogo(t *testing.T) {
	d, st := setup(t)
	q, err := NewQueue(d, st, logx.Discard(), QueueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	png, svg := "/brand/"+strings.Repeat("a", 32)+".png", "/brand/"+strings.Repeat("b", 32)+".svg"
	for _, row := range []model.SiteAsset{{Hash: strings.Repeat("a", 32), Ext: "png", Data: []byte("x")}, {Hash: strings.Repeat("b", 32), Ext: "svg", Data: []byte("x")}} {
		row.UsedAt = time.Now()
		if err := d.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ appURL, logo, want string }{
		{"https://panel.example.com/", png, "https://panel.example.com" + png},
		{"https://example.com/panel", png, "https://example.com/panel" + png},
		{"", png, ""},
		{"https://panel.example.com", svg, ""},
		{"", "https://cdn.example.com/logo.svg", "https://cdn.example.com/logo.svg"},
		{"https://panel.example.com", "", ""},
	} {
		if err := st.Set(map[string]any{"app_url": tc.appURL, "logo": tc.logo, "app_name": "Acme"}); err != nil {
			t.Fatal(err)
		}
		b := q.Brand()
		if b.Logo != tc.want {
			t.Errorf("app_url %q, logo %q: %q, want %q", tc.appURL, tc.logo, b.Logo, tc.want)
		}
	}
}
