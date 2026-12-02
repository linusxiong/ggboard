// Package resend is a small client for the Resend e-mail API (https://resend.com/docs): sending one message
// (POST /emails), sending up to MaxBatch messages in one request (POST /emails/batch), reading a received message
// (GET /emails/receiving/{id}) and verifying webhook signatures (Svix). It uses net/http only.
package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// BaseURL is the API root. Tests point it at an httptest server.
var BaseURL = "https://api.resend.com"

// MaxBatch is the largest number of messages POST /emails/batch accepts.
const MaxBatch = 100

// maxResponse bounds the response bodies read from the API (a received message with inlined images can be large).
const maxResponse = 32 << 20

// userAgent identifies the panel to Resend without revealing the installation.
const userAgent = "ggboard"

// Client calls the Resend API with one API key. The zero HTTP uses a client with a 30 s timeout.
type Client struct {
	APIKey string
	HTTP   *http.Client
}

var defaultHTTP = &http.Client{Timeout: 30 * time.Second}

// Email is one outgoing message (the fields of POST /emails that the panel uses).
type Email struct {
	From    string            `json:"from"`
	To      []string          `json:"to"`
	Subject string            `json:"subject"`
	HTML    string            `json:"html,omitempty"`
	Text    string            `json:"text,omitempty"`
	ReplyTo string            `json:"reply_to,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Error is a non-2xx answer of the API. Name is Resend's error code (validation_error, rate_limit_exceeded, ...).
type Error struct {
	Status     int
	Name       string
	Message    string
	RetryAfter time.Duration // from the retry-after header of a 429
}

func (e *Error) Error() string {
	name := e.Name
	if name == "" {
		name = http.StatusText(e.Status)
	}
	if e.Message == "" {
		return fmt.Sprintf("resend: %d %s", e.Status, name)
	}
	return fmt.Sprintf("resend: %d %s: %s", e.Status, name, e.Message)
}

// Temporary reports whether the same request can succeed later: rate limiting (not an exhausted daily or monthly
// quota), a concurrent request with the same idempotency key, a locked resource and server errors. Validation,
// authentication, permission and quota errors need a change of the message or the account first.
func (e *Error) Temporary() bool {
	switch {
	case e.Status == http.StatusTooManyRequests:
		return e.Name != "daily_quota_exceeded" && e.Name != "monthly_quota_exceeded"
	case e.Status == http.StatusConflict:
		return e.Name == "concurrent_idempotent_requests" || e.Name == "resource_locked"
	case e.Status == http.StatusRequestTimeout:
		return true
	default:
		return e.Status >= 500
	}
}

// IsValidation reports whether err is Resend refusing the request's content (400 or 422 validation_error,
// invalid_parameter, missing_required_field, ...), as opposed to the key, the account or the service.
func IsValidation(err error) bool {
	var re *Error
	if !errors.As(err, &re) {
		return false
	}
	return re.Status == http.StatusUnprocessableEntity || (re.Status == http.StatusBadRequest && re.Name != "invalid_idempotency_key")
}

// Send delivers e with POST /emails and returns the message id. idempotencyKey, when not empty, makes a retry of
// the same request within 24 hours return the first answer instead of sending again.
func (c *Client) Send(ctx context.Context, e Email, idempotencyKey string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/emails", e, idempotencyKey, nil, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// BatchResult is the answer of SendBatch in permissive mode: the ids of the accepted messages and, by request index,
// the reason each refused message was not sent.
type BatchResult struct {
	IDs    []string
	Failed map[int]string
}

// SendBatch delivers up to MaxBatch messages with one POST /emails/batch in permissive validation mode, so an
// invalid message (for example a malformed address) is refused alone instead of failing the whole batch.
func (c *Client) SendBatch(ctx context.Context, es []Email, idempotencyKey string) (BatchResult, error) {
	if len(es) == 0 {
		return BatchResult{}, nil
	}
	if len(es) > MaxBatch {
		return BatchResult{}, fmt.Errorf("resend: batch of %d messages exceeds %d", len(es), MaxBatch)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Errors []struct {
			Index   int    `json:"index"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	hdr := http.Header{"X-Batch-Validation": {"permissive"}}
	if err := c.do(ctx, http.MethodPost, "/emails/batch", es, idempotencyKey, hdr, &out); err != nil {
		return BatchResult{}, err
	}
	res := BatchResult{IDs: make([]string, 0, len(out.Data))}
	for _, d := range out.Data {
		res.IDs = append(res.IDs, d.ID)
	}
	for _, e := range out.Errors {
		if e.Index < 0 || e.Index >= len(es) {
			continue
		}
		if res.Failed == nil {
			res.Failed = map[int]string{}
		}
		res.Failed[e.Index] = e.Message
	}
	return res, nil
}

// Authentication holds the sender checks Resend ran on a received message: pass, fail, gray, processing_failed or
// unknown each.
type Authentication struct {
	SPF   string `json:"spf"`
	DKIM  string `json:"dkim"`
	DMARC string `json:"dmarc"`
}

// ReceivedEmail is a message received on a Resend receiving domain (GET /emails/receiving/{id}).
type ReceivedEmail struct {
	ID             string          `json:"id"`
	From           string          `json:"from"`
	To             []string        `json:"to"`
	CC             []string        `json:"cc"`
	ReceivedFor    []string        `json:"received_for"`
	Subject        string          `json:"subject"`
	HTML           string          `json:"html"`
	Text           string          `json:"text"`
	MessageID      string          `json:"message_id"`
	Headers        map[string]any  `json:"headers"`
	Authentication *Authentication `json:"authentication"`
	CreatedAt      string          `json:"created_at"`
}

// Header returns the first value of the message header name (case-insensitive), "" when absent.
func (e *ReceivedEmail) Header(name string) string {
	for k, v := range e.Headers {
		if !strings.EqualFold(k, name) {
			continue
		}
		switch x := v.(type) {
		case string:
			return x
		case []any:
			if len(x) > 0 {
				s, _ := x[0].(string)
				return s
			}
		}
	}
	return ""
}

// Received fetches the content of a received message. Inline images stay cid: references (html_format=cid), so a
// message with large pictures does not turn into a large response.
func (c *Client) Received(ctx context.Context, id string) (*ReceivedEmail, error) {
	if id == "" {
		return nil, errors.New("resend: empty received email id")
	}
	var out ReceivedEmail
	path := "/emails/receiving/" + url.PathEscape(id) + "?html_format=cid"
	if err := c.do(ctx, http.MethodGet, path, nil, "", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ErrUnavailable wraps failures to reach Resend or to read its answer (an API error is an *Error instead).
var ErrUnavailable = errors.New("resend: unavailable")

func (c *Client) do(ctx context.Context, method, path string, in any, idempotencyKey string, hdr http.Header, out any) error {
	if c.APIKey == "" {
		return errors.New("resend: API key is not configured")
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("resend: encode request: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(BaseURL, "/")+path, body)
	if err != nil {
		return fmt.Errorf("resend: %w", err)
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	hc := c.HTTP
	if hc == nil {
		hc = defaultHTTP
	}
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s %s: %w", ErrUnavailable, method, strings.SplitN(path, "?", 2)[0], err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("%w: read response: %w", ErrUnavailable, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return apiError(resp, raw)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%w: decode response: %w", ErrUnavailable, err)
	}
	return nil
}

// apiError builds the Error of a non-2xx response. The body is {"statusCode","name","message"}; any other body (a
// proxy's error page) is not copied into the error, which ends up in mail_logs.
func apiError(resp *http.Response, raw []byte) *Error {
	e := &Error{Status: resp.StatusCode}
	var body struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &body) == nil {
		e.Name, e.Message = body.Name, body.Message
	}
	if e.Message == "" && e.Name == "" {
		e.Message = "unexpected response"
	}
	e.Message = clip(e.Message, 300)
	if s := resp.Header.Get("Retry-After"); s != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n >= 0 {
			e.RetryAfter = time.Duration(n) * time.Second
		}
	}
	return e
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
