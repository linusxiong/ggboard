package ticket

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/mail/resend"
)

// WebhookPath is the route Resend delivers received mail to, under the API prefix (docs/API.md "Guest").
const WebhookPath = "/guest/mail/resend/webhook"

// Errors of RegisterWebhook.
var (
	ErrNoResendKey     = errors.New("ticket: resend_api_key is not set")
	ErrNoWebhookSecret = errors.New("ticket: Resend returned no signing secret")
)

// WebhookRegistration is the outcome of RegisterWebhook.
type WebhookRegistration struct {
	URL       string `json:"url"`
	WebhookID string `json:"webhook_id"`
	Created   bool   `json:"created"` // false: the webhook Resend already had for URL was reused
}

// RegisterWebhook makes Resend deliver email.received to endpoint and saves the webhook's signing secret as
// resend_webhook_secret. A webhook Resend already has for endpoint is reused (enabled and subscribed to
// email.received if it was not), so registering twice does not deliver every message twice. Resend errors are
// returned as *resend.Error.
func RegisterWebhook(ctx context.Context, a *app.App, endpoint string) (*WebhookRegistration, error) {
	key := strings.TrimSpace(a.Settings.String("resend_api_key"))
	if key == "" {
		return nil, ErrNoResendKey
	}
	c := resend.Client{APIKey: key}
	hooks, err := c.ListWebhooks(ctx)
	if err != nil {
		return nil, err
	}
	var hook *resend.Webhook
	created := false
	for _, h := range hooks {
		if strings.TrimRight(h.Endpoint, "/") == endpoint {
			if hook, err = c.GetWebhook(ctx, h.ID); err != nil {
				return nil, err
			}
			break
		}
	}
	if hook == nil {
		if hook, err = c.CreateWebhook(ctx, endpoint, []string{resend.EventEmailReceived}); err != nil {
			return nil, err
		}
		created = true
	} else if !hook.Subscribed(resend.EventEmailReceived) {
		events := hook.Events
		if !slices.Contains(events, resend.EventEmailReceived) {
			events = append(slices.Clone(events), resend.EventEmailReceived)
		}
		if err := c.UpdateWebhook(ctx, hook.ID, events, resend.WebhookEnabled); err != nil {
			return nil, err
		}
	}
	if !resend.ValidWebhookSecret(hook.SigningSecret) {
		return nil, ErrNoWebhookSecret
	}
	if err := a.Settings.Set(map[string]any{"resend_webhook_secret": hook.SigningSecret}); err != nil {
		return nil, err
	}
	return &WebhookRegistration{URL: endpoint, WebhookID: hook.ID, Created: created}, nil
}
