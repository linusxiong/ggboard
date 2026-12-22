package settings

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/model"
)

const assetPath = "/brand/0123456789abcdef0123456789abcdef.svg"

func fieldErrors(t *testing.T, err error) FieldErrors {
	t.Helper()
	var fe FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("want field errors, got %v", err)
	}
	return fe
}

func TestAppearanceDefaults(t *testing.T) {
	s, err := New(newDB(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(s.AllGrouped()[GroupAppearance])
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"brand_accent":"blue","favicon":"","footer_links":[],"footer_text":"","landing_content":{},` +
		`"landing_hero_effect":"network","landing_sections":["features","routing","plans","steps","clients","faq","cta"],` +
		`"logo":"","logo_dark":"","logo_display":"icon_text","show_powered_by":true}`
	if string(b) != want {
		t.Fatalf("appearance = %s", b)
	}
	if _, moved := s.AllGrouped()[GroupSite]["logo"]; moved {
		t.Fatal("logo is still in the site group")
	}
	if d, _ := Lookup("footer_text"); d.MaxLen == nil || *d.MaxLen != 300 || !d.SingleLine {
		t.Fatalf("footer_text = %+v", d)
	}
}

func TestAppearanceValues(t *testing.T) {
	d := newDB(t)
	s, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	long := func(n int) string { return strings.Repeat("字", n) }
	for _, tc := range []struct {
		key     string
		in, out any // out nil: refused
	}{
		{"logo_display", "image", "image"},
		{"logo_display", "text", nil},
		{"brand_accent", "graphite", "graphite"},
		{"brand_accent", "#ff0000", nil},
		{"landing_hero_effect", "none", "none"},
		{"landing_hero_effect", "", nil},
		{"landing_sections", []any{"faq", "plans", "faq"}, []string{"faq", "plans"}}, // order kept, repeats dropped
		{"landing_sections", []any{}, []string{}},
		{"landing_sections", []any{"hero"}, nil},
		{"show_powered_by", false, false},
		{"footer_text", " Example Ltd. 京ICP备00000000号 ", "Example Ltd. 京ICP备00000000号"},
		{"footer_text", long(300), long(300)},
		{"footer_text", long(301), nil},
		{"footer_text", "two\nlines", nil},
		{"footer_text", "bell\a", nil},
		{"logo_dark", "https://cdn.example.com/dark.svg", "https://cdn.example.com/dark.svg"},
		{"logo_dark", "cdn.example.com/dark.svg", "https://cdn.example.com/dark.svg"},
		{"logo_dark", "/dark.svg", nil},
		{"logo_dark", "data:image/png;base64,AA==", nil},
		{"favicon", "/brand/short.svg", nil},
		{"favicon", "/brand/0123456789abcdef0123456789abcdef.gif", nil},
		{"favicon", "/brand/0123456789ABCDEF0123456789ABCDEF.svg", nil},
		{"footer_links", []any{map[string]any{"label": " Status ", "url": "status.example.com"}, map[string]any{"label": "", "url": " "},
			map[string]any{"label": "Mail", "url": "mailto:help@example.com?subject=Hi"}},
			[]FooterLink{{"Status", "https://status.example.com"}, {"Mail", "mailto:help@example.com?subject=Hi"}}},
		{"footer_links", []any{}, []FooterLink{}},
		{"footer_links", map[string]any{}, nil},
		{"footer_links", "x", nil},
	} {
		err := s.Set(map[string]any{tc.key: tc.in})
		if tc.out == nil {
			if fe := fieldErrors(t, err); len(fe[tc.key]) != 1 {
				t.Errorf("%s = %q: errors %v", tc.key, tc.in, fe)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(s.Get(tc.key), tc.out) {
			t.Errorf("%s = %q: %v, saved %#v", tc.key, tc.in, err, s.Get(tc.key))
		}
		// The stored form loads as the same value.
		if err := s.Reload(t.Context()); err != nil || !reflect.DeepEqual(s.Get(tc.key), tc.out) {
			t.Errorf("%s = %q: after a reload (%v) %#v", tc.key, tc.in, err, s.Get(tc.key))
		}
	}
	if err := s.Set(map[string]any{"landing_sections": nil, "footer_links": nil}); err != nil || len(s.Strings("landing_sections")) != 7 || len(s.FooterLinks()) != 0 {
		t.Fatalf("reset: %v", err)
	}
}

func TestLandingContent(t *testing.T) {
	s, err := New(newDB(t))
	if err != nil {
		t.Fatal(err)
	}
	var in any
	if err := json.Unmarshal([]byte(`{
		"zh-CN": {
			"eyebrow": "", "title": "  标题  ", "highlight": null, "subtitle": "一\r\n二", "cta_primary": "注册",
			"features": [{"icon": "bolt", "title": "快", "body": "很快"}, {"icon": "", "title": "稳", "body": ""}, {"icon": "lock", "title": " ", "body": ""}],
			"faq": [{"q": "问？", "a": "答\n第二行"}, {"q": "", "a": ""}, {}]
		},
		"en": {"title": " ", "features": [], "faq": null}
	}`), &in); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(map[string]any{"landing_content": in}); err != nil {
		t.Fatal(err)
	}
	want := LandingContent{"zh-CN": {
		Title: "标题", Subtitle: "一\n二", CTAPrimary: "注册",
		Features: []LandingFeature{{"bolt", "快", "很快"}, {"sparkles", "稳", ""}}, // the icon has a default; a row without text is dropped
		FAQ:      []LandingFAQ{{"问？", "答\n第二行"}},
	}}
	if got := s.LandingContent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("content = %+v", got)
	}
	if err := s.Reload(t.Context()); err != nil || !reflect.DeepEqual(s.LandingContent(), want) {
		t.Fatalf("after a reload: %v %+v", err, s.LandingContent())
	}
	// Saving what GET returned changes nothing.
	if err := s.Set(map[string]any{"landing_content": s.Get("landing_content")}); err != nil || !reflect.DeepEqual(s.LandingContent(), want) {
		t.Fatalf("round trip: %v %+v", err, s.LandingContent())
	}

	long := func(n int) string { return strings.Repeat("a", n) }
	many := func(n int, v any) []any { return slices.Repeat([]any{v}, n) }
	fe := fieldErrors(t, s.Set(map[string]any{"landing_content": map[string]any{
		"fr": map[string]any{},
		"en": "text",
		"zh-CN": map[string]any{
			"eyebrow": long(61), "title": long(81), "subtitle": long(301), "cta_body": 5, "plans_title": "a\nb", "headline": "x",
			"features": []any{map[string]any{"icon": "rocket", "title": "t"}, map[string]any{"body": "b", "url": "x"}, "text"},
			"faq":      []any{map[string]any{"q": long(121), "a": long(1001)}, map[string]any{"q": "q"}, map[string]any{"a": "a"}},
		},
	}}))
	keys := []string{}
	for k, msgs := range fe {
		if len(msgs) != 1 {
			t.Errorf("%s: %v", k, msgs)
		}
		keys = append(keys, strings.TrimPrefix(k, "landing_content."))
	}
	slices.Sort(keys)
	if got, want := strings.Join(keys, " "), "en fr zh-CN.cta_body zh-CN.eyebrow zh-CN.faq.0.a zh-CN.faq.0.q zh-CN.faq.1.a zh-CN.faq.2.q "+
		"zh-CN.features.0.icon zh-CN.features.1.title zh-CN.features.1.url zh-CN.features.2 zh-CN.headline zh-CN.plans_title zh-CN.subtitle zh-CN.title"; got != want {
		t.Errorf("error fields\n%s\nwant\n%s", got, want)
	}
	fe = fieldErrors(t, s.Set(map[string]any{"landing_content": map[string]any{"en": map[string]any{
		"features": many(7, map[string]any{"title": "t"}), "faq": many(13, map[string]any{"q": "q", "a": "a"}),
	}}}))
	if len(fe["landing_content.en.features"]) != 1 || len(fe["landing_content.en.faq"]) != 1 {
		t.Errorf("too many entries: %v", fe)
	}
	if fe := fieldErrors(t, s.Set(map[string]any{"landing_content": []any{}})); len(fe["landing_content"]) != 1 {
		t.Errorf("a list: %v", fe)
	}
	// Every text at its limit: one language fits the value column on MySQL (64 KiB), two Chinese ones do not.
	full := func(c string) map[string]any {
		x := func(n int) string { return strings.Repeat(c, n) }
		return map[string]any{
			"eyebrow": x(60), "title": x(80), "highlight": x(80), "subtitle": x(300), "cta_primary": x(80), "cta_secondary": x(80),
			"features_title": x(80), "plans_title": x(80), "plans_subtitle": x(300), "cta_title": x(80), "cta_body": x(300),
			"features": many(6, map[string]any{"title": x(80), "body": x(300)}), "faq": many(12, map[string]any{"q": x(120), "a": x(1000)}),
		}
	}
	if fe := fieldErrors(t, s.Set(map[string]any{"landing_content": map[string]any{"zh-CN": full("字"), "en": full("字")}})); len(fe["landing_content"]) != 1 {
		t.Errorf("too much text: %v", fe)
	}
	if !reflect.DeepEqual(s.LandingContent(), want) {
		t.Fatal("a refused value was saved")
	}
	if err := s.Set(map[string]any{"landing_content": map[string]any{"zh-CN": full("字")}}); err != nil {
		t.Errorf("one full language: %v", err)
	}

	fe = fieldErrors(t, s.Set(map[string]any{"footer_links": []any{
		map[string]any{"label": long(41), "url": "https://example.com"}, map[string]any{"label": "a"}, map[string]any{"url": "https://example.com"},
		map[string]any{"label": "a", "url": "javascript:alert(1)"}, map[string]any{"label": "a", "url": "mailto:nobody"}, map[string]any{"label": "a", "url": "/tos"},
	}}))
	for _, k := range []string{"0.label", "1.url", "2.label", "3.url", "4.url", "5.url"} {
		if len(fe["footer_links."+k]) != 1 {
			t.Errorf("footer_links.%s: %v", k, fe)
		}
	}
	if len(fe) != 6 {
		t.Errorf("footer link errors = %v", fe)
	}
	if fe := fieldErrors(t, s.Set(map[string]any{"footer_links": many(9, map[string]any{"label": "a", "url": "https://example.com"})})); len(fe["footer_links"]) != 1 {
		t.Errorf("nine links: %v", fe)
	}
}

// An image setting takes the path of an uploaded image only while the image exists, and saving it counts as use.
func TestImageSettingsNeedTheUploadedImage(t *testing.T) {
	d := newDB(t)
	s, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	fe := fieldErrors(t, s.Set(map[string]any{"logo": assetPath, "app_name": "Acme"}))
	if len(fe["logo"]) != 1 || len(fe) != 1 || s.String("logo") != "" || s.String("app_name") != "GG Bond" {
		t.Fatalf("missing image: %v, logo %q, app_name %q", fe, s.String("logo"), s.String("app_name"))
	}
	old := time.Now().Add(-48 * time.Hour)
	hash, ext, _ := model.ParseSiteAssetPath(assetPath)
	if err := d.Create(&model.SiteAsset{Hash: hash, Ext: ext, ContentType: "image/svg+xml", Data: []byte("x"), UsedAt: old}).Error; err != nil {
		t.Fatal(err)
	}
	if fe := fieldErrors(t, s.Set(map[string]any{"favicon": strings.TrimSuffix(assetPath, "svg") + "png"})); len(fe["favicon"]) != 1 {
		t.Fatalf("another extension: %v", fe)
	}
	if err := s.Set(map[string]any{"logo": " " + assetPath + " "}); err != nil || s.String("logo") != assetPath {
		t.Fatalf("existing image: %v %q", err, s.String("logo"))
	}
	var row model.SiteAsset
	if err := d.First(&row, "hash = ?", hash).Error; err != nil || time.Since(row.UsedAt) > time.Minute {
		t.Fatalf("used_at = %v (%v)", row.UsedAt, err)
	}
}

// Values saved before logo moved to this group load unchanged; a value this version does not know falls back to the
// default instead of breaking the page.
func TestStoredAppearanceValues(t *testing.T) {
	d := newDB(t)
	for k, v := range map[string]string{
		"logo": `"https://cdn.example.com/logo.png"`, "logo_dark": `"/brand/x"`, "brand_accent": `"mauve"`,
		"landing_sections": `["features","testimonials"]`, "landing_content": `{"zh-CN":{"title":5}}`, "footer_links": `{"a":1}`,
	} {
		if err := d.Create(&model.Setting{Key: k, Value: v}).Error; err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	if s.String("logo") != "https://cdn.example.com/logo.png" || s.String("logo_dark") != "" || s.String("brand_accent") != "blue" ||
		len(s.Strings("landing_sections")) != 7 || len(s.LandingContent()) != 0 || len(s.FooterLinks()) != 0 {
		t.Fatalf("loaded %v", s.AllGrouped()[GroupAppearance])
	}
}

func TestVersionChangesWithTheValues(t *testing.T) {
	s, err := New(newDB(t))
	if err != nil {
		t.Fatal(err)
	}
	v := s.Version()
	if err := s.Set(map[string]any{"captcha_provider": "mystery"}); err == nil || s.Version() != v {
		t.Fatalf("a refused save: %v, version %d → %d", err, v, s.Version())
	}
	if err := s.Set(map[string]any{"app_name": "Acme"}); err != nil || s.Version() == v {
		t.Fatalf("a save: %v, version still %d", err, v)
	}
}
