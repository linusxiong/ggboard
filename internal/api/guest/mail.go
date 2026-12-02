package guest

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/httpx"
	"github.com/linusxiong/ggboard/internal/mail/resend"
	ticketsvc "github.com/linusxiong/ggboard/internal/service/ticket"
)

// ResendWebhookPath is the Resend webhook route under the API prefix (docs/API.md "Guest").
const ResendWebhookPath = ticketsvc.WebhookPath

// maxWebhookBody bounds a webhook delivery (events carry metadata only; the message is fetched separately).
const maxWebhookBody = 256 << 10

// Webhook deliveries that fail the signature check allowed per client address, as for payment notifications.
const (
	webhookMissRate  = 60
	webhookMissBurst = 120
)

// registerMail mounts POST /guest/mail/resend/webhook (received mail for tickets by e-mail).
func registerMail(g *gin.RouterGroup, a *app.App) {
	misses := httpx.NewLimiter(httpx.Per(webhookMissRate, time.Minute), webhookMissBurst)
	g.POST(strings.TrimPrefix(ResendWebhookPath, "/guest"), func(c *gin.Context) {
		key := httpx.KeyByIP(c)
		if misses.Exhausted(key) {
			misses.Deny(c, "resend_webhook_miss", key)
			return
		}
		resendWebhook(c, a, func() { misses.Allow(key) })
	})
}

// resendWebhook verifies a Resend (Svix) delivery and files email.received events as tickets. Other event types
// are acknowledged and ignored. A failure worth a redelivery (Resend or the database unavailable) answers 503, so
// Resend retries it; the message id makes a redelivery of a filed message a no-op.
func resendWebhook(c *gin.Context, a *app.App, miss func()) {
	secret := a.Settings.String("resend_webhook_secret")
	if secret == "" || !ticketsvc.EmailEnabled(a) {
		miss()
		httpx.Fail(c, httpx.NotFound("tickets by e-mail are off"))
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxWebhookBody+1))
	if err != nil || len(body) > maxWebhookBody {
		miss()
		httpx.Fail(c, httpx.BadRequest("invalid webhook body"))
		return
	}
	if err := resend.VerifyWebhook(secret, c.Request.Header, body, time.Now()); err != nil {
		miss()
		httpx.Logger(c).Warn("resend webhook refused", "err", err)
		httpx.Fail(c, httpx.Unauthorized("invalid webhook signature"))
		return
	}
	var ev resend.Event
	if err := json.Unmarshal(body, &ev); err != nil {
		httpx.Logger(c).Warn("resend webhook: undecodable event ignored", "err", err)
		httpx.OK(c, ticketsvc.InboundResult{Outcome: ticketsvc.InboundIgnored, Reason: "undecodable event"})
		return
	}
	if ev.Type != resend.EventEmailReceived {
		httpx.OK(c, ticketsvc.InboundResult{Outcome: ticketsvc.InboundIgnored, Reason: "event " + ev.Type})
		return
	}
	res, err := ticketsvc.New(a).HandleInbound(c.Request.Context(), ev.Data.EmailID)
	if err != nil {
		httpx.Logger(c).Error("resend webhook: received mail not filed", "email_id", ev.Data.EmailID, "err", err)
		httpx.Fail(c, httpx.NewError(http.StatusServiceUnavailable, "mail_unavailable", "received mail not filed, retry later").WithCause(err))
		return
	}
	log := httpx.Logger(c).With("email_id", ev.Data.EmailID, "outcome", res.Outcome, "ticket_id", res.TicketID)
	if res.Outcome == ticketsvc.InboundIgnored {
		log.Info("received mail ignored", "reason", res.Reason)
	} else {
		log.Info("received mail filed")
	}
	httpx.OK(c, res)
}
