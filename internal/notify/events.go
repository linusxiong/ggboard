package notify

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/payment"
	plansvc "github.com/linusxiong/ggboard/internal/service/plan"
)

// Limits applied by the builders (runes).
const (
	MaxFieldLen   = 256 // field values
	MaxExcerptLen = 200 // ticket messages quoted in Body
	MaxUALen      = 80  // admin_login user agent
)

// F returns a field.
func F(key, value string) Field { return Field{Key: key, Value: value} }

// New returns an event of type t with its localized title, the given body, At = now and the non-empty fields
// (values are cut to MaxFieldLen). Producers outside this package build their events with New, e.g.
//
//	notify.Emit(a, notify.New(a, notify.TypeSubscriptionLeak, body, notify.F("email", u.Email), notify.F("ip", ip)))
//
// The result goes to administrators only; set UserID to address a user as well.
func New(a *app.App, t Type, body string, fields ...Field) Event {
	ev := Event{Type: t, Title: Title(Locale(a), t), Body: body, Admin: true, At: time.Now()}
	for _, f := range fields {
		if f.Value = strings.TrimSpace(f.Value); f.Value != "" {
			f.Value = Truncate(f.Value, MaxFieldLen)
			ev.Fields = append(ev.Fields, f)
		}
	}
	return ev
}

// Broadcast is an administrator's message to one user (bulk mail sent to Telegram as well): title is the mail
// subject, body the content (Markdown when markdown is set). It is not delivered to administrators.
func Broadcast(userID uint64, title, body string, markdown bool) Event {
	return forUser(Event{Type: TypeBroadcast, Title: strings.TrimSpace(title), Body: body, Markdown: markdown, At: time.Now()},
		userID, false)
}

func forUser(ev Event, userID uint64, admin bool) Event {
	id := userID
	ev.UserID, ev.Admin = &id, admin
	return ev
}

// Money formats cents with the site's currency symbol ("¥12.00"; "12.00 CNY" without a symbol).
func Money(a *app.App, cents int64) string {
	if sym := a.Settings.String("currency_symbol"); sym != "" {
		return sym + payment.FormatAmount(cents)
	}
	return strings.TrimSpace(payment.FormatAmount(cents) + " " + a.Settings.String("currency"))
}

// Truncate cuts s to at most n runes, ending with "…" when it was longer.
func Truncate(s string, n int) string {
	if n <= 0 || utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// Mask hides the middle of an account number or address: "abc***xyz" (at most 3 characters kept at each end,
// fewer for short values).
func Mask(s string) string {
	r := []rune(strings.TrimSpace(s))
	switch n := len(r); {
	case n == 0:
		return ""
	case n <= 2:
		return "***"
	case n <= 6:
		return string(r[:1]) + "***" + string(r[n-1:])
	default:
		return string(r[:3]) + "***" + string(r[n-3:])
	}
}

// Cancel reasons of order_cancel.
const (
	ReasonTimeout = "timeout"
	ReasonAdmin   = "admin"
)

// Order describes an order for the order_* events.
type Order struct {
	UserID     uint64
	Email      string
	Plan       string
	Period     string // model period key, localized by the builders
	Amount     int64  // cents
	TradeNo    string
	Gateway    string // order_paid: payment method name ("" for free, balance or manual payments)
	CallbackNo string // order_paid
	Reason     string // order_cancel: ReasonTimeout or ReasonAdmin
}

func (o Order) fields(a *app.App, locale string) []Field {
	return []Field{
		F("email", o.Email), F("plan", o.Plan), F("period", plansvc.PeriodLabel(o.Period, locale)),
		F("amount", Money(a, o.Amount)), F("trade_no", o.TradeNo),
	}
}

// OrderNew is order_new (administrators): email, plan, period, amount, trade_no.
func OrderNew(a *app.App, o Order) Event {
	return New(a, TypeOrderNew, "", o.fields(a, Locale(a))...)
}

// OrderPaid is order_paid (administrators and the buyer): email, plan, period, amount, trade_no, gateway,
// callback_no.
func OrderPaid(a *app.App, o Order) Event {
	l := Locale(a)
	fs := append(o.fields(a, l), F("gateway", o.Gateway), F("callback_no", o.CallbackNo))
	return forUser(New(a, TypeOrderPaid, T(l, "body.order_paid"), fs...), o.UserID, true)
}

// OrderCancel is order_cancel (administrators): email, plan, period, amount, trade_no, reason.
func OrderCancel(a *app.App, o Order) Event {
	l := Locale(a)
	reason := ""
	if o.Reason != "" {
		reason = T(l, "reason."+o.Reason)
	}
	return New(a, TypeOrderCancel, "", append(o.fields(a, l), F("reason", reason))...)
}

// Sign-in methods of admin_login.
const (
	MethodPassword = "password"
	MethodTOTP     = "totp"
	MethodBackup   = "backup"
	MethodPasskey  = "passkey"
)

// Login describes an administrator or staff sign-in.
type Login struct {
	Email   string
	IsAdmin bool   // false = staff
	Method  string // MethodPassword, MethodTOTP, MethodBackup or MethodPasskey
	IP      string
	UA      string
	At      time.Time
}

// AdminLogin is admin_login (administrators): email, role, method, ip, ua (MaxUALen), time.
func AdminLogin(a *app.App, in Login) Event {
	l := Locale(a)
	role := "staff"
	if in.IsAdmin {
		role = "admin"
	}
	at := in.At
	if at.IsZero() {
		at = time.Now()
	}
	ev := New(a, TypeAdminLogin, T(l, "body.admin_login"),
		F("email", in.Email), F("role", T(l, "role."+role)), F("method", T(l, "method."+in.Method)),
		F("ip", in.IP), F("ua", Truncate(in.UA, MaxUALen)), F("time", at.Local().Format("2006-01-02 15:04:05")))
	ev.At = at
	return ev
}

// Ticket describes a ticket for ticket_new / ticket_user_reply / ticket_reply.
type Ticket struct {
	ID      uint64
	UserID  uint64
	Email   string
	Subject string
	Level   int    // 0 low, 1 medium, 2 high
	Message string // the new message, quoted (MaxExcerptLen) in Body
}

// TicketNew is ticket_new (administrators): subject, level, user; Body quotes the first message.
func TicketNew(a *app.App, t Ticket) Event {
	l := Locale(a)
	return New(a, TypeTicketNew, excerpt(t.Message),
		F("subject", t.Subject), F("level", T(l, "level."+strconv.Itoa(t.Level))), F("user", t.Email))
}

// TicketUserReply is ticket_user_reply (administrators): subject, level, user; Body quotes the reply.
func TicketUserReply(a *app.App, t Ticket) Event {
	l := Locale(a)
	return New(a, TypeTicketUserReply, excerpt(t.Message),
		F("subject", t.Subject), F("level", T(l, "level."+strconv.Itoa(t.Level))), F("user", t.Email))
}

// TicketReply is ticket_reply (the ticket's user; administrators only when they subscribed to it): subject;
// Body quotes the staff reply.
func TicketReply(a *app.App, t Ticket) Event {
	return forUser(New(a, TypeTicketReply, excerpt(t.Message), F("subject", t.Subject)), t.UserID, true)
}

func excerpt(s string) string {
	return Truncate(strings.TrimSpace(s), MaxExcerptLen)
}

// Withdrawal describes a commission withdrawal request.
type Withdrawal struct {
	Email   string
	Amount  int64 // cents
	Method  string
	Account string // masked by the builder
}

// Withdraw is withdraw (administrators): user, amount, method, account (masked).
func Withdraw(a *app.App, w Withdrawal) Event {
	return New(a, TypeWithdraw, "",
		F("user", w.Email), F("amount", Money(a, w.Amount)), F("method", w.Method), F("account", Mask(w.Account)))
}

// RemindExpire is remind_expire for one user; expiresAt is already formatted.
func RemindExpire(a *app.App, userID uint64, expiresAt string) Event {
	body := fmt.Sprintf(T(Locale(a), "body.remind_expire"), expiresAt)
	return forUser(New(a, TypeRemindExpire, body), userID, false)
}

// RemindTraffic is remind_traffic for one user (used/total already formatted).
func RemindTraffic(a *app.App, userID uint64, percent int64, used, total string) Event {
	body := fmt.Sprintf(T(Locale(a), "body.remind_traffic"), percent, used, total)
	return forUser(New(a, TypeRemindTraffic, body), userID, false)
}

// SubscriptionLeak is subscription_leak (administrators and the affected user): user, distinct (client IPs that fetched the subscription
// within the detector's window). Its signature matches the subscription leak detector, so the integrator can
// wire it with EmitSubscriptionLeak.
func SubscriptionLeak(a *app.App, u *model.User, distinct int) Event {
	body := fmt.Sprintf(T(Locale(a), "body.subscription_leak"), distinct)
	var email string
	if u != nil {
		email = u.Email
	}
	ev := New(a, TypeSubscriptionLeak, body, F("user", email), F("distinct", strconv.Itoa(distinct)))
	if u != nil {
		// The affected user hears about it too (Telegram when bound); admins always do.
		ev = forUser(ev, u.ID, true)
	}
	return ev
}

// Reset describes an administrator's change of a user's subscription credentials for subscription_reset.
type Reset struct {
	UserID    uint64
	Token     bool   // the subscription token changed: the old link no longer works
	UUID      bool   // the uuid (node credential) changed
	SignedOut bool   // password_version was bumped: every session of the user ended
	URL       string // the user's subscription page (app_url + "/subscription"; "" without app_url)
}

// SubscriptionReset is subscription_reset (the user only: an administrator did it). Body says what was reset
// and that the old link (or node settings) no longer works, that the user was signed out (r.SignedOut), and to
// sign in again and import the new link; field site = r.URL when set. It never carries the new link or token.
func SubscriptionReset(a *app.App, r Reset) Event {
	l := Locale(a)
	what := "body.subscription_reset_link"
	switch {
	case r.Token && r.UUID:
		what = "body.subscription_reset_link_uuid"
	case r.UUID:
		what = "body.subscription_reset_uuid"
	}
	lines := []string{T(l, what)}
	if r.SignedOut {
		lines = append(lines, T(l, "body.subscription_reset_signed_out"))
	}
	lines = append(lines, T(l, "body.subscription_reset_action"))
	return forUser(New(a, TypeSubscriptionReset, strings.Join(lines, "\n"), F("site", r.URL)), r.UserID, false)
}

// EmitSubscriptionLeak emits SubscriptionLeak; it has the shape of subscription.LeakHook
// (func(a *app.App, u *model.User, distinct int)).
func EmitSubscriptionLeak(a *app.App, u *model.User, distinct int) {
	Emit(a, SubscriptionLeak(a, u, distinct))
}

// Update describes a newer panel release for panel_update.
type Update struct {
	Current  string // the running version as `ggboard version` prints it ("v1.2.3-4-gabc1234")
	Latest   string // the newer release ("1.2.4")
	Security bool   // its notes have a Security section
	URL      string // its release page
}

// PanelUpdate is panel_update (administrators): current, latest, security (yes/no), url. Body asks to upgrade
// soon when it is a security update.
func PanelUpdate(a *app.App, u Update) Event {
	l := Locale(a)
	body, security := T(l, "body.panel_update"), T(l, "answer.no")
	if u.Security {
		body, security = T(l, "body.panel_update_security"), T(l, "answer.yes")
	}
	return New(a, TypePanelUpdate, body,
		F("current", u.Current), F("latest", u.Latest), F("security", security), F("release", u.URL))
}

// Test is the administrators' test message: the site name and URL.
func Test(a *app.App) Event {
	site := a.Settings.String("app_name")
	if u := strings.TrimSpace(a.Settings.String("app_url")); u != "" {
		site += " · " + u
	}
	return New(a, TypeTest, T(Locale(a), "body.test"), F("site", site))
}
