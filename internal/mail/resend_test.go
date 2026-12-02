package mail

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/logx"
	"github.com/linusxiong/ggboard/internal/mail/resend"
	"github.com/linusxiong/ggboard/internal/model"
)

// batcher is a BatchMailer: its first call blocks on a gate so the test can queue messages behind it; batchErr
// decides each message's result.
type batcher struct {
	gate     *gate
	mu       sync.Mutex
	singles  []Message
	batches  [][]Message
	batchErr func(m Message, attempt int) error
	attempts map[string]int
}

func (b *batcher) MaxBatch() int { return 3 }

func (b *batcher) wait(ctx context.Context) error {
	b.gate.once.Do(func() { close(b.gate.entered) })
	select {
	case <-b.gate.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *batcher) result(m Message) error {
	b.attempts[m.ID]++
	if b.batchErr == nil {
		return nil
	}
	return b.batchErr(m, b.attempts[m.ID])
}

func (b *batcher) Send(ctx context.Context, m Message) error {
	if err := b.wait(ctx); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.singles = append(b.singles, m)
	return b.result(m)
}

func (b *batcher) SendBatch(ctx context.Context, msgs []Message) []error {
	errs := make([]error, len(msgs))
	if err := b.wait(ctx); err != nil {
		for i := range errs {
			errs[i] = err
		}
		return errs
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.batches = append(b.batches, append([]Message(nil), msgs...))
	for i, m := range msgs {
		errs[i] = b.result(m)
	}
	return errs
}

func TestQueueBatchesWaitingMessages(t *testing.T) {
	d, st := setup(t)
	q, err := NewQueue(d, st, logx.Discard(), QueueOptions{Retries: 2, Backoff: func(int) time.Duration { return time.Millisecond }})
	if err != nil {
		t.Fatal(err)
	}
	b := &batcher{gate: newGate(), attempts: map[string]int{}}
	b.batchErr = func(m Message, attempt int) error {
		switch {
		case m.To == "bad@example.com":
			return Permanent(errors.New("refused"))
		case m.To == "flaky@example.com" && attempt == 1:
			return errors.New("temporary")
		}
		return nil
	}
	q.SetMailer(b)
	q.Start()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := q.Enqueue(Message{To: "first@example.com"}); err != nil {
		t.Fatal(err)
	}
	<-b.gate.entered // the worker sends "first" alone and blocks
	for _, to := range []string{"a@example.com", "bad@example.com", "flaky@example.com", "c@example.com", "d@example.com"} {
		if err := q.Enqueue(Message{To: to}); err != nil {
			t.Fatal(err)
		}
	}
	b.gate.open()
	if err := q.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.singles) != 2 || b.singles[0].To != "first@example.com" || b.singles[1].To != "flaky@example.com" {
		t.Fatalf("single sends = %+v", b.singles) // the lone message and the lone retry
	}
	var sizes []int
	for _, batch := range b.batches {
		sizes = append(sizes, len(batch))
	}
	if len(sizes) != 2 || sizes[0] != 3 || sizes[1] != 2 {
		t.Fatalf("batch sizes = %v, want [3 2]", sizes)
	}
	if b.attempts[b.batches[0][2].ID] != 2 || b.batches[0][2].To != "flaky@example.com" {
		t.Fatal("the temporary failure inside a batch must be retried")
	}
	if s := q.Stats(); s.Sent != 5 || s.Failed != 1 || s.Pending != 0 {
		t.Fatalf("stats = %+v", s)
	}
	var failed []model.MailLog
	d.Where("error IS NOT NULL").Find(&failed)
	if len(failed) != 1 || failed[0].Email != "bad@example.com" {
		t.Fatalf("failed logs = %+v", failed)
	}
	ids := map[string]bool{}
	for _, batch := range b.batches {
		for _, m := range batch {
			if m.ID == "" || ids[m.ID] {
				t.Fatalf("message ids must be set and unique: %+v", batch)
			}
			ids[m.ID] = true
		}
	}
}

// resendServer fakes the Resend API: /emails answers with an id, /emails/batch with batch (nil: all accepted).
func resendServer(t *testing.T, batch func(w http.ResponseWriter, es []resend.Email)) *[]string {
	t.Helper()
	var mu sync.Mutex
	calls := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*calls = append(*calls, r.URL.Path+" "+r.Header.Get("Idempotency-Key"))
		mu.Unlock()
		switch r.URL.Path {
		case "/emails":
			var e resend.Email
			_ = json.NewDecoder(r.Body).Decode(&e)
			if e.To[0] == "invalid@example.com" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"name":"validation_error","message":"Invalid to"}`)
				return
			}
			_, _ = io.WriteString(w, `{"id":"one"}`)
		case "/emails/batch":
			var es []resend.Email
			_ = json.NewDecoder(r.Body).Decode(&es)
			if batch != nil {
				batch(w, es)
				return
			}
			_, _ = io.WriteString(w, `{"data":[]}`)
		}
	}))
	old := resend.BaseURL
	resend.BaseURL = srv.URL
	t.Cleanup(func() { resend.BaseURL = old; srv.Close() })
	return calls
}

func TestResendMailer(t *testing.T) {
	m, err := NewResend(ResendConfig{APIKey: "re_test", FromAddress: "noreply@example.com", FromName: `Panel "GG", Inc.`})
	if err != nil {
		t.Fatal(err)
	}
	if m.from != `"Panel \"GG\", Inc." <noreply@example.com>` {
		t.Fatalf("from = %s", m.from)
	}
	if got := formatFrom("猪猪侠\r\nBcc: x@example.com", "a@example.com"); got != `"猪猪侠 Bcc: x@example.com" <a@example.com>` {
		t.Fatalf("formatFrom = %q", got)
	}
	for _, cfg := range []ResendConfig{{FromAddress: "a@example.com"}, {APIKey: "k"}, {APIKey: "k", FromAddress: "A <a@example.com>"}} {
		if _, err := NewResend(cfg); err == nil {
			t.Fatalf("NewResend(%+v) must fail", cfg)
		}
	}

	t.Run("permissive batch", func(t *testing.T) {
		calls := resendServer(t, func(w http.ResponseWriter, es []resend.Email) {
			_, _ = io.WriteString(w, `{"data":[{"id":"a"}],"errors":[{"index":1,"message":"Invalid to"}]}`)
		})
		msgs := []Message{{ID: "1", To: "a@example.com"}, {ID: "2", To: "b@example.com"}}
		errs := m.SendBatch(context.Background(), msgs)
		if errs[0] != nil || !IsPermanent(errs[1]) {
			t.Fatalf("errs = %v", errs)
		}
		again := m.SendBatch(context.Background(), msgs)
		if again[0] != nil || (*calls)[0] != (*calls)[1] || !strings.HasPrefix((*calls)[0], "/emails/batch ggboard-batch-") {
			t.Fatalf("a retry of the same batch must reuse its idempotency key: %v", *calls)
		}
	})

	t.Run("strict refusal falls back to single sends", func(t *testing.T) {
		calls := resendServer(t, func(w http.ResponseWriter, es []resend.Email) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"name":"validation_error","message":"Invalid to"}`)
		})
		errs := m.SendBatch(context.Background(), []Message{{ID: "1", To: "a@example.com"}, {ID: "2", To: "invalid@example.com"}})
		if errs[0] != nil || !IsPermanent(errs[1]) || len(*calls) != 3 || (*calls)[1] != "/emails ggboard-msg-1" {
			t.Fatalf("errs = %v, calls = %v", errs, *calls)
		}
	})

	t.Run("temporary batch failure", func(t *testing.T) {
		var n atomic.Int32
		resendServer(t, func(w http.ResponseWriter, es []resend.Email) {
			n.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"name":"rate_limit_exceeded","message":"slow down"}`)
		})
		errs := m.SendBatch(context.Background(), []Message{{To: "a@example.com"}, {To: "b@example.com"}})
		if errs[0] == nil || IsPermanent(errs[0]) || IsPermanent(errs[1]) || n.Load() != 1 {
			t.Fatalf("errs = %v", errs)
		}
	})
}

func TestDriverSelectionResend(t *testing.T) {
	_, st := setup(t)
	if err := st.Set(map[string]any{"email_driver": "resend", "app_name": "Example"}); err != nil {
		t.Fatal(err)
	}
	if _, err := FromSettings(st, logx.Discard()); err == nil {
		t.Fatal("resend without an API key must fail")
	}
	if err := st.Set(map[string]any{"resend_api_key": "re_test", "email_from_address": "noreply@example.com"}); err != nil {
		t.Fatal(err)
	}
	m, err := FromSettings(st, logx.Discard())
	if err != nil {
		t.Fatal(err)
	}
	r, ok := m.(*ResendMailer)
	if !ok || r.from != "Example <noreply@example.com>" {
		t.Fatalf("resend mailer = %#v", m)
	}
	var _ BatchMailer = r
}
