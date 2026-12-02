package resend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve points BaseURL at h for the test.
func serve(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	old := BaseURL
	BaseURL = srv.URL
	t.Cleanup(func() { BaseURL = old; srv.Close() })
}

func TestSend(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/emails" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer re_test" || r.Header.Get("Idempotency-Key") != "msg-1" {
			t.Errorf("headers %v", r.Header)
		}
		var e map[string]any
		if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
			t.Error(err)
		}
		if e["from"] != "Panel <noreply@example.com>" || e["reply_to"] != "support@example.com" || e["subject"] != "Hi" {
			t.Errorf("body %v", e)
		}
		if _, ok := e["headers"]; ok {
			t.Error("empty headers must be omitted")
		}
		_, _ = io.WriteString(w, `{"id":"49a3999c"}`)
	})
	c := &Client{APIKey: "re_test"}
	id, err := c.Send(context.Background(), Email{
		From: "Panel <noreply@example.com>", To: []string{"user@example.com"}, Subject: "Hi", Text: "x",
		ReplyTo: "support@example.com",
	}, "msg-1")
	if err != nil || id != "49a3999c" {
		t.Fatalf("Send = %q, %v", id, err)
	}
}

func TestSendErrors(t *testing.T) {
	cases := []struct {
		status    int
		body      string
		temporary bool
		invalid   bool
	}{
		{422, `{"statusCode":422,"name":"validation_error","message":"Invalid to field"}`, false, true},
		{401, `{"statusCode":401,"name":"validation_error","message":"API key is invalid"}`, false, false},
		{403, `{"name":"validation_error","message":"domain is not verified"}`, false, false},
		{429, `{"name":"rate_limit_exceeded","message":"Too many requests"}`, true, false},
		{429, `{"name":"daily_quota_exceeded","message":"quota"}`, false, false},
		{409, `{"name":"concurrent_idempotent_requests","message":"busy"}`, true, false},
		{409, `{"name":"invalid_idempotent_request","message":"different body"}`, false, false},
		{500, `<html>bad gateway</html>`, true, false},
		{503, `{"name":"service_unavailable","message":"later"}`, true, false},
	}
	for _, tc := range cases {
		serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		})
		_, err := (&Client{APIKey: "re_test"}).Send(context.Background(), Email{From: "a@example.com", To: []string{"b@example.com"}}, "")
		var re *Error
		if !errors.As(err, &re) {
			t.Fatalf("%d: err = %v", tc.status, err)
		}
		if re.Temporary() != tc.temporary || IsValidation(err) != tc.invalid || re.Status != tc.status {
			t.Errorf("%d %s: temporary=%v validation=%v", tc.status, re.Name, re.Temporary(), IsValidation(err))
		}
		if strings.Contains(err.Error(), "<html>") {
			t.Errorf("error copies a non-JSON body: %v", err)
		}
		if tc.status == 429 && re.RetryAfter != 2*time.Second {
			t.Errorf("retry after = %v", re.RetryAfter)
		}
	}
	if _, err := (&Client{}).Send(context.Background(), Email{}, ""); err == nil {
		t.Fatal("a client without a key must refuse")
	}
}

func TestSendBatchPermissive(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/emails/batch" || r.Header.Get("X-Batch-Validation") != "permissive" || r.Header.Get("Idempotency-Key") != "batch-x" {
			t.Errorf("request %s %v", r.URL.Path, r.Header)
		}
		var es []Email
		if err := json.NewDecoder(r.Body).Decode(&es); err != nil || len(es) != 3 {
			t.Errorf("batch body: %v %d", err, len(es))
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"a"},{"id":"c"}],"errors":[{"index":1,"message":"Invalid to field"},{"index":9,"message":"out of range"}]}`)
	})
	es := []Email{{To: []string{"a@example.com"}}, {To: []string{"bad"}}, {To: []string{"c@example.com"}}}
	res, err := (&Client{APIKey: "re_test"}).SendBatch(context.Background(), es, "batch-x")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.IDs) != 2 || len(res.Failed) != 1 || res.Failed[1] != "Invalid to field" {
		t.Fatalf("result %+v", res)
	}
	if _, err := (&Client{APIKey: "k"}).SendBatch(context.Background(), make([]Email, MaxBatch+1), ""); err == nil {
		t.Fatal("an oversized batch must be refused locally")
	}
}

func TestReceived(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/emails/receiving/4ef9a417" || r.URL.Query().Get("html_format") != "cid" {
			t.Errorf("request %s %s", r.Method, r.URL)
		}
		_, _ = io.WriteString(w, `{"object":"email","id":"4ef9a417","from":"Ann <ann@example.com>","to":["support@example.com"],
			"received_for":["support+t1-abc@example.com"],"subject":"Help","html":"<p>Hi</p>","text":null,
			"message_id":"<x@example.com>","authentication":{"spf":"pass","dkim":"pass","dmarc":"pass"}}`)
	})
	e, err := (&Client{APIKey: "re_test"}).Received(context.Background(), "4ef9a417")
	if err != nil {
		t.Fatal(err)
	}
	if e.From != "Ann <ann@example.com>" || e.Text != "" || e.HTML != "<p>Hi</p>" || e.ReceivedFor[0] != "support+t1-abc@example.com" ||
		e.Authentication == nil || e.Authentication.DMARC != "pass" {
		t.Fatalf("received %+v", e)
	}
}

func TestVerifyWebhook(t *testing.T) {
	// Svix's documented example (docs.svix.com/receiving/verifying-payloads/how-manual).
	secret := "whsec_plJ3nmyCDGBKInavdOK15jsl"
	body := []byte(`{"event_type":"ping","data":{"success":true}}`)
	h := http.Header{}
	h.Set("svix-id", "msg_loFOjxBNrRLzqYUf")
	h.Set("svix-timestamp", "1731705121")
	h.Set("svix-signature", "v1,bm9ub3RoaXM= v1,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0=")
	at := time.Unix(1731705121, 0)
	if err := VerifyWebhook(secret, h, body, at.Add(time.Minute)); err != nil {
		t.Fatalf("valid delivery refused: %v", err)
	}
	if err := VerifyWebhook(secret, h, append(body, ' '), at); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("modified body: %v", err)
	}
	if err := VerifyWebhook(secret, h, body, at.Add(WebhookTolerance+time.Second)); !errors.Is(err, ErrWebhookTimestamp) {
		t.Fatalf("stale delivery: %v", err)
	}
	if err := VerifyWebhook("whsec_", h, body, at); !errors.Is(err, ErrWebhookSecret) {
		t.Fatalf("empty secret: %v", err)
	}
	if err := VerifyWebhook(secret, http.Header{}, body, at); !errors.Is(err, ErrWebhookHeaders) {
		t.Fatalf("missing headers: %v", err)
	}
	h.Set("svix-signature", "v2,rAvfW3dJ/X/qxhsaXPOyyCGmRKsaKWcsNccKXlIktD0=")
	if err := VerifyWebhook(secret, h, body, at); !errors.Is(err, ErrWebhookSignature) {
		t.Fatalf("unknown version accepted: %v", err)
	}
	if !ValidWebhookSecret(secret) || ValidWebhookSecret("whsec_***") || ValidWebhookSecret("") {
		t.Fatal("ValidWebhookSecret")
	}
}
