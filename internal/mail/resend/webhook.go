package resend

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// WebhookTolerance is how far a webhook's svix-timestamp may be from the local clock. It bounds replays of a
// captured request (Svix's own libraries use 5 minutes).
const WebhookTolerance = 5 * time.Minute

// Webhook verification errors.
var (
	ErrWebhookSecret    = errors.New("resend: webhook signing secret is not configured or malformed")
	ErrWebhookHeaders   = errors.New("resend: webhook headers missing")
	ErrWebhookTimestamp = errors.New("resend: webhook timestamp outside tolerance")
	ErrWebhookSignature = errors.New("resend: webhook signature mismatch")
)

// VerifyWebhook checks a webhook delivery as Svix signs it: svix-signature holds space-separated "v1,<base64>"
// HMAC-SHA256 signatures of "<svix-id>.<svix-timestamp>.<raw body>", keyed with the base64 part of the
// "whsec_..." signing secret. now is the local time (time.Now outside tests).
func VerifyWebhook(secret string, h http.Header, body []byte, now time.Time) error {
	key, err := webhookKey(secret)
	if err != nil {
		return err
	}
	id, ts, sigs := h.Get("svix-id"), h.Get("svix-timestamp"), h.Get("svix-signature")
	if id == "" || ts == "" || sigs == "" {
		return ErrWebhookHeaders
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return ErrWebhookTimestamp
	}
	if d := now.Sub(time.Unix(sec, 0)); d > WebhookTolerance || d < -WebhookTolerance {
		return ErrWebhookTimestamp
	}
	want := Sign(key, id, ts, body)
	for _, s := range strings.Fields(sigs) {
		version, sig, ok := strings.Cut(s, ",")
		if !ok || version != "v1" {
			continue
		}
		if hmac.Equal([]byte(sig), []byte(want)) {
			return nil
		}
	}
	return ErrWebhookSignature
}

// Sign returns the base64 v1 signature of a delivery (tests sign their requests with it).
func Sign(key []byte, id, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id))
	mac.Write([]byte{'.'})
	mac.Write([]byte(timestamp))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// webhookKey decodes the HMAC key of a "whsec_<base64>" signing secret.
func webhookKey(secret string) ([]byte, error) {
	s := strings.TrimSpace(secret)
	s = strings.TrimPrefix(s, "whsec_")
	if s == "" {
		return nil, ErrWebhookSecret
	}
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		if key, err = base64.RawStdEncoding.DecodeString(s); err != nil {
			return nil, ErrWebhookSecret
		}
	}
	if len(key) == 0 {
		return nil, ErrWebhookSecret
	}
	return key, nil
}

// ValidWebhookSecret reports whether secret is a usable "whsec_..." signing secret.
func ValidWebhookSecret(secret string) bool {
	_, err := webhookKey(secret)
	return err == nil
}

// Event is a webhook delivery. Only the fields the panel reads are decoded.
type Event struct {
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`
	Data      struct {
		EmailID string `json:"email_id"`
	} `json:"data"`
}

// EventEmailReceived is the event type of an incoming message.
const EventEmailReceived = "email.received"
