package admin_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/mail/resend"
	"github.com/linusxiong/ggboard/internal/mail/resend/resendtest"
	ticketsvc "github.com/linusxiong/ggboard/internal/service/ticket"
	"github.com/linusxiong/ggboard/internal/testutil"
)

const resendWebhookAPI = "/api/v1/admin/settings/resend/webhook"

func TestAdminResendWebhook(t *testing.T) {
	e := newOpsEnv(t)
	in := resendtest.NewInbox(t)
	e.expect(t, http.MethodPost, resendWebhookAPI, nil, e.staffTok, http.StatusForbidden)
	e.expect(t, http.MethodPost, resendWebhookAPI, nil, e.userTok, http.StatusForbidden)

	// Settings missing: field errors, Resend not called.
	if err := testutil.DecodeError(t, testutil.Do(t, e.r, http.MethodPost, resendWebhookAPI, nil, e.adminTok)); err.Errors["app_url"] == nil {
		t.Fatalf("no app_url = %+v", err)
	}
	if err := e.a.Settings.Set(map[string]any{"app_url": "https://panel.example.com/"}); err != nil {
		t.Fatal(err)
	}
	if err := testutil.DecodeError(t, testutil.Do(t, e.r, http.MethodPost, resendWebhookAPI, nil, e.adminTok)); err.Errors["resend_api_key"] == nil {
		t.Fatalf("no key = %+v", err)
	}

	// Enabling no longer waits for the secret: the endpoint fills it in.
	if err := e.a.Settings.Set(map[string]any{
		"email_ticket_enable": true, "email_ticket_address": "help@inbound.example.com", "resend_api_key": "re_full",
	}); err != nil {
		t.Fatal(err)
	}
	if ticketsvc.EmailEnabled(e.a) {
		t.Fatal("tickets by e-mail must stay off until the webhook secret is set")
	}
	in.Lock()
	in.Hooks = []resend.Webhook{{ID: "other", Endpoint: "https://elsewhere.example.com/hook", Events: []string{"email.sent"}, Status: "enabled", SigningSecret: resendtest.Secret}}
	in.Unlock()

	want := "https://panel.example.com/api/v1/guest/mail/resend/webhook"
	res := testutil.Decode[ticketsvc.WebhookRegistration](t, testutil.Do(t, e.r, http.MethodPost, resendWebhookAPI, nil, e.adminTok))
	if !res.Created || res.URL != want || res.WebhookID != "wh_2" {
		t.Fatalf("first registration = %+v", res)
	}
	if got := e.a.Settings.String("resend_webhook_secret"); got != resendtest.HookSecret || !ticketsvc.EmailEnabled(e.a) {
		t.Fatalf("secret = %q, enabled = %v", got, ticketsvc.EmailEnabled(e.a))
	}

	// Again, after the webhook was switched off in Resend: reused and switched back on, not duplicated.
	in.Lock()
	in.Hooks[1].Status, in.Hooks[1].Events = resend.WebhookDisabled, []string{"email.bounced"}
	in.Unlock()
	if err := e.a.Settings.Set(map[string]any{"resend_webhook_secret": resendtest.Secret}); err != nil {
		t.Fatal(err)
	}
	res = testutil.Decode[ticketsvc.WebhookRegistration](t, testutil.Do(t, e.r, http.MethodPost, resendWebhookAPI, nil, e.adminTok))
	in.Lock()
	hook, created, updated := in.Hooks[1], in.Created, in.Updated
	in.Unlock()
	if res.Created || res.WebhookID != "wh_2" || created != 1 || updated != 1 || !hook.Subscribed(resend.EventEmailReceived) ||
		len(hook.Events) != 2 || e.a.Settings.String("resend_webhook_secret") != resendtest.HookSecret {
		t.Fatalf("second registration = %+v, hook %+v, created %d, updated %d", res, hook, created, updated)
	}

	// A sending-only key: Resend answers 401, reported on the key field.
	in.Lock()
	in.Status = http.StatusUnauthorized
	in.Unlock()
	if err := testutil.DecodeError(t, testutil.Do(t, e.r, http.MethodPost, resendWebhookAPI, nil, e.adminTok)); err.Errors["resend_api_key"] == nil {
		t.Fatalf("refused key = %+v", err)
	}
	// Resend down: 502, the key not echoed.
	in.Lock()
	in.Status = http.StatusServiceUnavailable
	in.Unlock()
	rec := testutil.Do(t, e.r, http.MethodPost, resendWebhookAPI, nil, e.adminTok)
	if err := testutil.DecodeError(t, rec); err.Status != http.StatusBadGateway || err.Code != "resend_unavailable" {
		t.Fatalf("resend down = %+v", err)
	}
	if strings.Contains(rec.Body.String(), "re_full") {
		t.Fatal("API key leaked")
	}
}
