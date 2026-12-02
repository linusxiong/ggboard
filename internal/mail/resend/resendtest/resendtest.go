// Package resendtest fakes the Resend receiving API and signs webhook deliveries for tests.
package resendtest

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/mail/resend"
)

// Secret is a webhook signing secret for tests.
var Secret = "whsec_" + base64.StdEncoding.EncodeToString([]byte("ggboard-test-webhook-signing-key"))

// Inbox serves GET /emails/receiving/{id} from the messages added to it, and the webhooks API (list, get, create,
// update) from Hooks, and points resend.BaseURL at itself for the test. Status, when set, is answered to every
// request instead. Fields are read and set under the lock (Lock/Unlock) while a request may be running.
type Inbox struct {
	mu     sync.Mutex
	emails map[string]resend.ReceivedEmail
	Status int
	Gets   int // GET /emails/receiving requests
	// Hooks are the account's webhooks; created ones get the id "wh_<n>" and the secret HookSecret.
	Hooks   []resend.Webhook
	Created int // POST /webhooks requests
	Updated int // PATCH /webhooks/{id} requests
}

// HookSecret is the signing secret of the webhooks Inbox creates.
var HookSecret = "whsec_" + base64.StdEncoding.EncodeToString([]byte("ggboard-test-created-webhook-key"))

// NewInbox starts an Inbox.
func NewInbox(t testing.TB) *Inbox {
	t.Helper()
	in := &Inbox{emails: map[string]resend.ReceivedEmail{}}
	srv := httptest.NewServer(http.HandlerFunc(in.serve))
	old := resend.BaseURL
	resend.BaseURL = srv.URL
	t.Cleanup(func() { resend.BaseURL = old; srv.Close() })
	return in
}

// Add stores e under its ID.
func (in *Inbox) Add(e resend.ReceivedEmail) {
	in.mu.Lock()
	in.emails[e.ID] = e
	in.mu.Unlock()
}

func (in *Inbox) serve(w http.ResponseWriter, r *http.Request) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.Status != 0 {
		w.WriteHeader(in.Status)
		_, _ = w.Write([]byte(`{"name":"application_error","message":"down"}`))
		return
	}
	if r.URL.Path == "/webhooks" || strings.HasPrefix(r.URL.Path, "/webhooks/") {
		in.webhooks(w, r)
		return
	}
	in.Gets++
	id, ok := strings.CutPrefix(r.URL.Path, "/emails/receiving/")
	e, found := in.emails[id]
	if r.Method != http.MethodGet || !ok || !found || r.Header.Get("Authorization") == "Bearer " {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"name":"not_found","message":"Email not found"}`))
		return
	}
	_ = json.NewEncoder(w).Encode(e)
}

// Received returns the body and signed headers of an email.received delivery for emailID.
func Received(t testing.TB, emailID string) ([]byte, map[string]string) {
	t.Helper()
	return Delivery(t, Secret, map[string]any{
		"type": resend.EventEmailReceived, "created_at": time.Now().UTC().Format(time.RFC3339),
		"data": map[string]any{"email_id": emailID},
	})
}

// Delivery signs event with secret as Svix does.
func Delivery(t testing.TB, secret string, event any) ([]byte, map[string]string) {
	t.Helper()
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil {
		t.Fatal(err)
	}
	id, ts := "msg_test", strconv.FormatInt(time.Now().Unix(), 10)
	return body, map[string]string{
		"svix-id": id, "svix-timestamp": ts, "svix-signature": "v1," + resend.Sign(key, id, ts, body),
		"Content-Type": "application/json",
	}
}

// Lock and Unlock guard the exported fields while the server may be answering.
func (in *Inbox) Lock()   { in.mu.Lock() }
func (in *Inbox) Unlock() { in.mu.Unlock() }

func (in *Inbox) webhooks(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/webhooks"), "/")
	find := func() int {
		for i, h := range in.Hooks {
			if h.ID == id {
				return i
			}
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"name":"not_found","message":"Webhook not found"}`))
		return -1
	}
	switch {
	case r.Method == http.MethodGet && id == "":
		list := make([]resend.Webhook, len(in.Hooks))
		for i, h := range in.Hooks {
			h.SigningSecret = "" // the list leaves secrets out
			list[i] = h
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "has_more": false, "data": list})
	case r.Method == http.MethodGet:
		if i := find(); i >= 0 {
			_ = json.NewEncoder(w).Encode(in.Hooks[i])
		}
	case r.Method == http.MethodPost && id == "":
		var body struct {
			Endpoint string   `json:"endpoint"`
			Events   []string `json:"events"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || !strings.HasPrefix(body.Endpoint, "http") || len(body.Events) == 0 {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"name":"validation_error","message":"Invalid endpoint"}`))
			return
		}
		in.Created++
		h := resend.Webhook{
			ID: "wh_" + strconv.Itoa(len(in.Hooks)+1), Endpoint: body.Endpoint, Events: body.Events,
			Status: resend.WebhookEnabled, SigningSecret: HookSecret,
		}
		in.Hooks = append(in.Hooks, h)
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "webhook", "id": h.ID, "signing_secret": h.SigningSecret})
	case r.Method == http.MethodPatch:
		i := find()
		if i < 0 {
			return
		}
		var body struct {
			Events []string `json:"events"`
			Status string   `json:"status"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		in.Updated++
		if body.Events != nil {
			in.Hooks[i].Events = body.Events
		}
		if body.Status != "" {
			in.Hooks[i].Status = body.Status
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "webhook", "id": id})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
