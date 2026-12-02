package admin

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/auth"
	"github.com/linusxiong/ggboard/internal/httpx"
	"github.com/linusxiong/ggboard/internal/mail/resend"
	ticketsvc "github.com/linusxiong/ggboard/internal/service/ticket"
)

// settingsResendWebhookHandler is POST /admin/settings/resend/webhook: makes Resend deliver email.received to
// <app_url>/api/v1/guest/mail/resend/webhook (creating the webhook, or reusing the one Resend has for that URL) and
// saves its signing secret as resend_webhook_secret → {url, webhook_id, created}.
func settingsResendWebhookHandler(a *app.App) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !requireLiveAdmin(c, a) {
			return
		}
		base := strings.TrimRight(strings.TrimSpace(a.Settings.String("app_url")), "/")
		if u, err := url.Parse(base); base == "" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			httpx.Fail(c, httpx.FieldError("app_url", "set the public URL of the panel first (Resend calls <app_url>/api/v1/guest/mail/resend/webhook)"))
			return
		}
		res, err := ticketsvc.RegisterWebhook(c.Request.Context(), a, base+httpx.APIPrefix+ticketsvc.WebhookPath)
		if err != nil {
			resendFailAdmin(c, err)
			return
		}
		httpx.Logger(c).Info("admin registered the resend webhook", "admin_id", auth.CurrentUser(c).ID,
			"webhook_id", res.WebhookID, "created", res.Created)
		httpx.OK(c, res)
	}
}

// resendFailAdmin renders RegisterWebhook errors: a missing or refused key is a field error on resend_api_key, an
// endpoint Resend refuses one on app_url, and Resend being unreachable 502 resend_unavailable.
func resendFailAdmin(c *gin.Context, err error) {
	var re *resend.Error
	switch {
	case errors.Is(err, ticketsvc.ErrNoResendKey):
		httpx.Fail(c, httpx.FieldError("resend_api_key", "set and save the Resend API key first"))
	case errors.As(err, &re) && (re.Status == http.StatusUnauthorized || re.Status == http.StatusForbidden):
		httpx.Fail(c, httpx.FieldError("resend_api_key", "Resend refused the API key (registering a webhook needs full access)"))
	case errors.As(err, &re) && re.Status >= 400 && re.Status < 500 && re.Status != http.StatusTooManyRequests:
		httpx.Fail(c, httpx.FieldError("app_url", "Resend refused the webhook URL: "+re.Message))
	case errors.As(err, &re) || errors.Is(err, ticketsvc.ErrNoWebhookSecret) || errors.Is(err, resend.ErrUnavailable):
		httpx.Logger(c).Warn("resend: webhook registration failed", "err", err)
		httpx.Fail(c, httpx.NewError(http.StatusBadGateway, "resend_unavailable", "Resend is unavailable, try again later").WithCause(err))
	default:
		httpx.Fail(c, err)
	}
}
