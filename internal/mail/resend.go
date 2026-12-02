package mail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	netmail "net/mail"
	"strings"

	"github.com/linusxiong/ggboard/internal/mail/resend"
)

// ResendConfig configures the Resend driver.
type ResendConfig struct {
	APIKey      string
	FromAddress string // on a domain verified in Resend
	FromName    string
}

// ResendMailer sends through the Resend API: one message with POST /emails, several with POST /emails/batch.
type ResendMailer struct {
	client resend.Client
	from   string
}

// NewResend validates cfg and returns a Resend mailer.
func NewResend(cfg ResendConfig) (*ResendMailer, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, errors.New("mail: resend API key is not configured")
	}
	addr, err := netmail.ParseAddress(strings.TrimSpace(cfg.FromAddress))
	if err != nil || addr.Name != "" {
		return nil, errors.New("mail: from address is not configured")
	}
	return &ResendMailer{client: resend.Client{APIKey: strings.TrimSpace(cfg.APIKey)}, from: formatFrom(cfg.FromName, addr.Address)}, nil
}

// formatFrom builds Resend's `Name <address>` sender: the name is quoted when it contains RFC 5322 specials, and
// line breaks are dropped so a setting cannot add headers.
func formatFrom(name, address string) string {
	name = strings.Join(strings.Fields(strings.NewReplacer("\r", " ", "\n", " ").Replace(name)), " ")
	if name == "" {
		return address
	}
	if strings.ContainsAny(name, `()<>[]:;@\,."`) {
		name = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name) + `"`
	}
	return name + " <" + address + ">"
}

func (m *ResendMailer) email(msg Message) resend.Email {
	return resend.Email{From: m.from, To: []string{msg.To}, Subject: msg.Subject, HTML: msg.HTML, Text: msg.Text, ReplyTo: msg.ReplyTo}
}

// Send delivers msg with POST /emails.
func (m *ResendMailer) Send(ctx context.Context, msg Message) error {
	key := ""
	if msg.ID != "" {
		key = "ggboard-msg-" + msg.ID
	}
	_, err := m.client.Send(ctx, m.email(msg), key)
	return resendErr(err)
}

// MaxBatch is resend.MaxBatch.
func (m *ResendMailer) MaxBatch() int { return resend.MaxBatch }

// SendBatch delivers msgs with one POST /emails/batch in permissive mode: a message Resend refuses fails alone,
// permanently. When the whole batch is refused as invalid, each message is sent on its own, so one bad message
// costs only itself. Any other failure of the request is the error of every message.
func (m *ResendMailer) SendBatch(ctx context.Context, msgs []Message) []error {
	errs := make([]error, len(msgs))
	if len(msgs) == 1 {
		errs[0] = m.Send(ctx, msgs[0])
		return errs
	}
	es := make([]resend.Email, len(msgs))
	for i, msg := range msgs {
		es[i] = m.email(msg)
	}
	res, err := m.client.SendBatch(ctx, es, batchKey(msgs))
	switch {
	case err == nil:
		for i, reason := range res.Failed {
			errs[i] = Permanent(fmt.Errorf("mail: resend refused the message: %s", reason))
		}
	case resend.IsValidation(err):
		for i, msg := range msgs {
			if ctx.Err() != nil {
				errs[i] = ctx.Err()
				continue
			}
			errs[i] = m.Send(ctx, msg)
		}
	default:
		err = resendErr(err)
		for i := range errs {
			errs[i] = err
		}
	}
	return errs
}

// batchKey is the idempotency key of a batch: a digest of its message ids, so a retry of the same messages after a
// lost answer is recognised by Resend. A batch with a message without an id gets none.
func batchKey(msgs []Message) string {
	h := sha256.New()
	for _, m := range msgs {
		if m.ID == "" {
			return ""
		}
		h.Write([]byte(m.ID))
		h.Write([]byte{0})
	}
	return "ggboard-batch-" + hex.EncodeToString(h.Sum(nil))[:40]
}

// resendErr marks the errors that retrying cannot fix as permanent (see resend.Error.Temporary); transport errors
// stay temporary.
func resendErr(err error) error {
	if err == nil {
		return nil
	}
	var re *resend.Error
	if errors.As(err, &re) && !re.Temporary() {
		return Permanent(fmt.Errorf("mail: %w", err))
	}
	return fmt.Errorf("mail: %w", err)
}
