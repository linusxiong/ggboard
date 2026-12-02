package guest_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/linusxiong/ggboard/internal/api/guest"
	"github.com/linusxiong/ggboard/internal/mail/resend"
	"github.com/linusxiong/ggboard/internal/mail/resend/resendtest"
	"github.com/linusxiong/ggboard/internal/model"
	ticketsvc "github.com/linusxiong/ggboard/internal/service/ticket"
	"github.com/linusxiong/ggboard/internal/testutil"
)

const resendHook = "/api/v1" + guest.ResendWebhookPath

func postRaw(t *testing.T, h http.Handler, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, resendHook, bytes.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestResendWebhook(t *testing.T) {
	inbox := resendtest.NewInbox(t)
	a := testutil.NewTestApp(t)
	r := testutil.NewRouterWith(t, a, guest.Register)
	u := testutil.CreateUser(t, a, "carol@example.com")

	// Off until configured.
	body, hdr := resendtest.Received(t, "m1")
	testutil.ExpectStatus(t, postRaw(t, r, body, hdr), http.StatusNotFound)

	if err := a.Settings.Set(map[string]any{
		"email_ticket_enable": true, "email_ticket_address": "help@inbound.example.com",
		"resend_api_key": "re_test", "resend_webhook_secret": resendtest.Secret,
	}); err != nil {
		t.Fatal(err)
	}
	inbox.Add(resend.ReceivedEmail{
		ID: "m1", From: "carol@example.com", To: []string{"help@inbound.example.com"}, Subject: "Refund",
		Text: "Please refund order 42.", Authentication: &resend.Authentication{SPF: "pass", DKIM: "pass", DMARC: "pass"},
	})

	// Bad signature, tampered body.
	bad := map[string]string{}
	for k, v := range hdr {
		bad[k] = v
	}
	bad["svix-signature"] = "v1,AAAA"
	testutil.ExpectStatus(t, postRaw(t, r, body, bad), http.StatusUnauthorized)
	testutil.ExpectStatus(t, postRaw(t, r, append([]byte(" "), body...), hdr), http.StatusUnauthorized)

	rec := postRaw(t, r, body, hdr)
	testutil.ExpectStatus(t, rec, http.StatusOK)
	res := testutil.Decode[ticketsvc.InboundResult](t, rec)
	if res.Outcome != ticketsvc.InboundCreated || res.TicketID == 0 {
		t.Fatalf("result = %+v", res)
	}
	var tk model.Ticket
	if err := a.DB.Preload("Messages").First(&tk, res.TicketID).Error; err != nil || tk.UserID != u.ID || tk.Subject != "Refund" {
		t.Fatalf("ticket = %+v, %v", tk, err)
	}

	// Redelivery (Svix retries) files nothing new.
	rec = postRaw(t, r, body, hdr)
	if res := testutil.Decode[ticketsvc.InboundResult](t, rec); res.Outcome != ticketsvc.InboundDuplicate {
		t.Fatalf("redelivery = %+v", res)
	}

	// Other events are acknowledged and ignored.
	body2, hdr2 := resendtest.Delivery(t, resendtest.Secret, map[string]any{"type": "email.delivered", "data": map[string]any{"email_id": "x"}})
	if res := testutil.Decode[ticketsvc.InboundResult](t, postRaw(t, r, body2, hdr2)); res.Outcome != ticketsvc.InboundIgnored {
		t.Fatalf("email.delivered = %+v", res)
	}

	// Resend unavailable: 503 so the delivery is retried.
	inbox.Status = http.StatusBadGateway
	body3, hdr3 := resendtest.Received(t, "m2")
	rec = postRaw(t, r, body3, hdr3)
	testutil.ExpectStatus(t, rec, http.StatusServiceUnavailable)
	if e := testutil.DecodeError(t, rec); e.Code != "mail_unavailable" {
		t.Fatalf("error = %+v", e)
	}
}

func TestEmailTicketSettingsValidation(t *testing.T) {
	a := testutil.NewTestApp(t)
	err := a.Settings.Set(map[string]any{"email_ticket_enable": true})
	if err == nil {
		t.Fatal("enabling without address, key and secret must fail")
	}
	for _, bad := range []map[string]any{
		{"email_ticket_address": "help+x@inbound.example.com"},
		{"email_ticket_address": "Help <help@inbound.example.com>"},
		{"email_ticket_address": "not-an-address"},
		{"email_ticket_enable": true, "email_ticket_address": "help@inbound.example.com", "resend_api_key": "re_x", "resend_webhook_secret": "plain"},
	} {
		if err := a.Settings.Set(bad); err == nil {
			t.Fatalf("Set(%v) must fail", bad)
		}
	}
	if err := a.Settings.Set(map[string]any{
		"email_ticket_enable": true, "email_ticket_address": " help@inbound.example.com ",
		"resend_api_key": "re_x", "resend_webhook_secret": resendtest.Secret,
	}); err != nil {
		t.Fatal(err)
	}
	if got := a.Settings.String("email_ticket_address"); got != "help@inbound.example.com" {
		t.Fatalf("address = %q", got)
	}
}
