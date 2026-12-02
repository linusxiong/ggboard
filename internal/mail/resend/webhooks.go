package resend

import (
	"context"
	"net/http"
	"net/url"
	"slices"
)

// Webhook is a webhook of the Resend account (GET /webhooks, GET /webhooks/{id}). SigningSecret is only set by
// GetWebhook and CreateWebhook.
type Webhook struct {
	ID            string   `json:"id"`
	Endpoint      string   `json:"endpoint"`
	Events        []string `json:"events"`
	Status        string   `json:"status"` // enabled or disabled
	SigningSecret string   `json:"signing_secret"`
}

// Webhook statuses.
const (
	WebhookEnabled  = "enabled"
	WebhookDisabled = "disabled"
)

// maxWebhookPages bounds ListWebhooks (100 webhooks a page).
const maxWebhookPages = 20

// ListWebhooks returns the webhooks of the account (full-access key).
func (c *Client) ListWebhooks(ctx context.Context) ([]Webhook, error) {
	var all []Webhook
	after := ""
	for range maxWebhookPages {
		q := url.Values{"limit": {"100"}}
		if after != "" {
			q.Set("after", after)
		}
		var page struct {
			HasMore bool      `json:"has_more"`
			Data    []Webhook `json:"data"`
		}
		if err := c.do(ctx, http.MethodGet, "/webhooks?"+q.Encode(), nil, "", nil, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Data...)
		if !page.HasMore || len(page.Data) == 0 {
			break
		}
		after = page.Data[len(page.Data)-1].ID
	}
	return all, nil
}

// GetWebhook returns webhook id with its signing secret.
func (c *Client) GetWebhook(ctx context.Context, id string) (*Webhook, error) {
	var out Webhook
	if err := c.do(ctx, http.MethodGet, "/webhooks/"+url.PathEscape(id), nil, "", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateWebhook subscribes endpoint to events and returns the new webhook's id and signing secret.
func (c *Client) CreateWebhook(ctx context.Context, endpoint string, events []string) (*Webhook, error) {
	in := map[string]any{"endpoint": endpoint, "events": events}
	var out Webhook
	if err := c.do(ctx, http.MethodPost, "/webhooks", in, "", nil, &out); err != nil {
		return nil, err
	}
	out.Endpoint, out.Events, out.Status = endpoint, events, WebhookEnabled
	return &out, nil
}

// UpdateWebhook sets the events and status of webhook id.
func (c *Client) UpdateWebhook(ctx context.Context, id string, events []string, status string) error {
	in := map[string]any{"events": events, "status": status}
	return c.do(ctx, http.MethodPatch, "/webhooks/"+url.PathEscape(id), in, "", nil, nil)
}

// Subscribed reports whether w is enabled and receives event.
func (w Webhook) Subscribed(event string) bool {
	return w.Status == WebhookEnabled && slices.Contains(w.Events, event)
}
