package guest_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/api/guest"
	"github.com/linusxiong/ggboard/internal/model"
	plansvc "github.com/linusxiong/ggboard/internal/service/plan"
	"github.com/linusxiong/ggboard/internal/testutil"
)

func TestConfigShape(t *testing.T) {
	a := testutil.NewTestApp(t)
	r := testutil.NewRouterWith(t, a, guest.Register)
	rec := testutil.Do(t, r, http.MethodGet, "/api/v1/guest/config", nil, "")
	raw := testutil.Decode[map[string]json.RawMessage](t, rec)
	want := []string{"app_name", "app_description", "app_url", "logo", "tos_url", "currency", "currency_symbol",
		"register_enabled", "email_verify", "email_whitelist_suffix", "invite_force", "captcha", "downloads", "locales",
		"passkey_enabled", "allow_user_rule_profile", "logo_dark", "logo_display", "favicon", "accent", "landing", "footer"}
	var got []string
	for k := range raw {
		got = append(got, k)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
	cfg := testutil.Decode[guest.Config](t, rec)
	if cfg.AppName != "GG Bond" || cfg.Currency != "CNY" || cfg.CurrencySymbol != "¥" || !cfg.RegisterEnabled ||
		cfg.EmailVerify || cfg.InviteForce || cfg.Captcha.Provider != "none" || cfg.Captcha.SiteKey != "" ||
		cfg.EmailWhitelistSuffix == nil || len(cfg.EmailWhitelistSuffix) != 0 || !slices.Equal(cfg.Locales, []string{"zh-CN", "en"}) {
		t.Fatalf("defaults = %+v", cfg)
	}
	var dl map[string]map[string]string
	if err := json.Unmarshal(raw["downloads"], &dl); err != nil || len(dl) != 4 || dl["ios"] == nil || len(dl["windows"]) != 2 {
		t.Fatalf("downloads = %s (%v)", raw["downloads"], err)
	}
	for key, want := range map[string]string{
		"logo": `""`, "logo_dark": `""`, "logo_display": `"icon_text"`, "favicon": `""`, "accent": `"blue"`,
		"landing": `{"hero_effect":"network","sections":["features","routing","plans","steps","clients","faq","cta"],"content":{"en":{},"zh-CN":{}}}`,
		"footer":  `{"text":"","links":[],"powered_by":true}`,
	} {
		if string(raw[key]) != want {
			t.Errorf("%s = %s, want %s", key, raw[key], want)
		}
	}
}

func TestConfigAppearance(t *testing.T) {
	a := testutil.NewTestApp(t, testutil.WithSettings(map[string]any{
		"logo_dark": "https://example.com/dark.svg", "logo_display": "image", "favicon": "https://example.com/f.ico", "brand_accent": "teal",
		"landing_hero_effect": "aurora", "landing_sections": []string{"plans", "faq"},
		"landing_content": map[string]any{"en": map[string]any{"title": "Fast <b>", "faq": []any{map[string]any{"q": "Q", "a": "A"}}}},
		"footer_text":     "ICP 1", "footer_links": []any{map[string]any{"label": "Status", "url": "https://status.example.com"}}, "show_powered_by": false,
	}))
	r := testutil.NewRouterWith(t, a, guest.Register)
	get := func() map[string]json.RawMessage {
		return testutil.Decode[map[string]json.RawMessage](t, testutil.Do(t, r, http.MethodGet, "/api/v1/guest/config", nil, ""))
	}
	expect := func(want map[string]string) {
		t.Helper()
		raw := get()
		for key, want := range want {
			if string(raw[key]) != want {
				t.Errorf("%s = %s, want %s", key, raw[key], want)
			}
		}
	}
	// The dark variant and the word mark mean nothing without a logo.
	expect(map[string]string{
		"logo": `""`, "logo_dark": `""`, "logo_display": `"icon_text"`, "favicon": `"https://example.com/f.ico"`, "accent": `"teal"`,
		"landing": `{"hero_effect":"aurora","sections":["plans","faq"],"content":{"en":{"title":"Fast \u003cb\u003e","faq":[{"q":"Q","a":"A"}]},"zh-CN":{}}}`,
		"footer":  `{"text":"ICP 1","links":[{"label":"Status","url":"https://status.example.com"}],"powered_by":false}`,
	})
	if err := a.Settings.Set(map[string]any{"logo": "https://example.com/logo.svg"}); err != nil {
		t.Fatal(err)
	}
	expect(map[string]string{"logo": `"https://example.com/logo.svg"`, "logo_dark": `"https://example.com/dark.svg"`, "logo_display": `"image"`})
}

// Both public answers have an ETag that changes with the content, and 304 has no body.
func TestPublicAnswersRevalidate(t *testing.T) {
	a := testutil.NewTestApp(t)
	r := testutil.NewRouterWith(t, a, guest.Register)
	for _, tc := range []struct {
		path   string
		change func() error
	}{
		{"/api/v1/guest/config", func() error { return a.Settings.Set(map[string]any{"app_name": "Next"}) }},
		{"/api/v1/guest/plans", func() error {
			err := a.DB.Create(&model.Plan{Name: "Basic", Content: strings.Repeat("- all nodes\n", 100), Show: true, Sell: true}).Error
			plansvc.InvalidateGuest(a)
			return err
		}},
	} {
		ask := func(h map[string]string) *httptest.ResponseRecorder {
			return testutil.DoWithHeaders(t, r, http.MethodGet, tc.path, nil, "", h)
		}
		first := ask(nil)
		tag := first.Header().Get("ETag")
		if first.Code != http.StatusOK || len(tag) < 10 || first.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: %d %v", tc.path, first.Code, first.Header())
		}
		for _, inm := range []string{tag, `"other", ` + tag, "W/" + tag} {
			if rec := ask(map[string]string{"If-None-Match": inm}); rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("ETag") != tag {
				t.Errorf("%s with %s: %d %q", tc.path, inm, rec.Code, rec.Body)
			}
		}
		if err := tc.change(); err != nil {
			t.Fatal(err)
		}
		next := ask(map[string]string{"If-None-Match": tag})
		if next.Code != http.StatusOK || next.Header().Get("ETag") == tag || next.Body.String() == first.Body.String() {
			t.Errorf("%s after a change: %d %v", tc.path, next.Code, next.Header())
		}
	}
}

func TestPlansFailure(t *testing.T) {
	a := testutil.NewTestApp(t)
	r := testutil.NewRouterWith(t, a, guest.Register)
	config, plans := guest.BootData(a)
	if err := a.DB.Migrator().DropTable(&model.Plan{}); err != nil {
		t.Fatal(err)
	}
	if rec := testutil.Do(t, r, http.MethodGet, "/api/v1/guest/plans", nil, ""); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "no such table") {
		t.Fatalf("plans: %d %s", rec.Code, rec.Body)
	}
	if p := plans(); p != nil {
		t.Fatalf("plans for the page = %s", p)
	}
	if !json.Valid(config()) {
		t.Fatalf("config for the page = %s", config())
	}
}

func TestConfigReflectsSettingsWithoutSecrets(t *testing.T) {
	const secret = "captcha-secret-must-not-leak"
	a := testutil.NewTestApp(t, testutil.WithSettings(map[string]any{
		"app_name": "Example", "app_url": "https://panel.example.com", "tos_url": "https://example.com/tos",
		"currency": "USD", "currency_symbol": "$", "stop_register": true, "email_verify": true, "invite_force": true,
		"email_whitelist_suffix": []string{"example.com"}, "captcha_provider": "turnstile",
		"captcha_site_key": "site-key", "captcha_secret": secret, "macos_download_url": "https://example.com/mac.dmg",
		"macos_version": "1.2.3", "email_password": "smtp-secret", "server_token": "node-secret-0123456789",
	}))
	r := testutil.NewRouterWith(t, a, guest.Register)
	rec := testutil.Do(t, r, http.MethodGet, "/api/v1/guest/config", nil, "")
	body := rec.Body.String()
	for _, s := range []string{secret, "smtp-secret", "node-secret"} {
		if strings.Contains(body, s) {
			t.Fatalf("secret %q leaked: %s", s, body)
		}
	}
	cfg := testutil.Decode[guest.Config](t, rec)
	if cfg.AppName != "Example" || cfg.Currency != "USD" || cfg.RegisterEnabled || !cfg.EmailVerify || !cfg.InviteForce ||
		cfg.Captcha.Provider != "turnstile" || cfg.Captcha.SiteKey != "site-key" || cfg.TosURL != "https://example.com/tos" {
		t.Fatalf("cfg = %+v", cfg)
	}
	// The whitelist is only published when it is enabled.
	if len(cfg.EmailWhitelistSuffix) != 0 {
		t.Fatalf("whitelist published while disabled: %v", cfg.EmailWhitelistSuffix)
	}
	if cfg.Downloads.MacOS.URL != "https://example.com/mac.dmg" || cfg.Downloads.MacOS.Version != "1.2.3" || cfg.Downloads.Windows.URL != "" {
		t.Fatalf("downloads = %+v", cfg.Downloads)
	}
	if err := a.Settings.Set(map[string]any{"email_whitelist_enable": true}); err != nil {
		t.Fatal(err)
	}
	cfg = testutil.Decode[guest.Config](t, testutil.Do(t, r, http.MethodGet, "/api/v1/guest/config", nil, ""))
	if !slices.Equal(cfg.EmailWhitelistSuffix, []string{"example.com"}) {
		t.Fatalf("whitelist = %v", cfg.EmailWhitelistSuffix)
	}
}
