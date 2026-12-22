package ticket_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/mail"
	"github.com/linusxiong/ggboard/internal/mail/resend"
	"github.com/linusxiong/ggboard/internal/mail/resend/resendtest"
	"github.com/linusxiong/ggboard/internal/model"
	ticketsvc "github.com/linusxiong/ggboard/internal/service/ticket"
	"github.com/linusxiong/ggboard/internal/testutil"
)

const ticketAddr = "support@inbound.example.com"

func emailTicketApp(t *testing.T) (*app.App, *resendtest.Inbox) {
	t.Helper()
	in := resendtest.NewInbox(t)
	a := testutil.NewTestApp(t, testutil.WithSettings(map[string]any{
		"email_ticket_enable": true, "email_ticket_address": ticketAddr,
		"resend_api_key": "re_test", "resend_webhook_secret": resendtest.Secret,
		"email_from_address": "noreply@example.com",
	}))
	return a, in
}

var pass = &resend.Authentication{SPF: "pass", DKIM: "pass", DMARC: "pass"}

func handle(t *testing.T, a *app.App, in *resendtest.Inbox, e resend.ReceivedEmail) ticketsvc.InboundResult {
	t.Helper()
	in.Add(e)
	res, err := ticketsvc.New(a).HandleInbound(t.Context(), e.ID)
	if err != nil {
		t.Fatalf("HandleInbound(%s): %v", e.ID, err)
	}
	return res
}

func messages(t *testing.T, a *app.App, ticketID uint64) []model.TicketMessage {
	t.Helper()
	var ms []model.TicketMessage
	if err := a.DB.Where("ticket_id = ?", ticketID).Order("id").Find(&ms).Error; err != nil {
		t.Fatal(err)
	}
	return ms
}

func TestEmailOpensTicketAndRepliesJoinIt(t *testing.T) {
	a, in := emailTicketApp(t)
	alice := testutil.CreateUser(t, a, "alice@example.com")
	staff := testutil.CreateAdmin(t, a, "staff@example.com")
	svc := ticketsvc.New(a)

	res := handle(t, a, in, resend.ReceivedEmail{
		ID: "e1", From: "Alice <Alice@Example.com>", To: []string{"Support <" + ticketAddr + ">"},
		Subject: "  Cannot   connect ", Text: "The HK node times out.\n\n-- \nAlice", Authentication: pass,
	})
	if res.Outcome != ticketsvc.InboundCreated || res.TicketID == 0 {
		t.Fatalf("first mail = %+v", res)
	}
	tk, err := svc.Get(t.Context(), res.TicketID, alice.ID)
	if err != nil || tk.Subject != "Cannot connect" || tk.Messages[0].Message != "The HK node times out." {
		t.Fatalf("ticket = %+v, %v", tk, err)
	}
	if again, err := svc.HandleInbound(t.Context(), "e1"); err != nil || again.Outcome != ticketsvc.InboundDuplicate {
		t.Fatalf("redelivery = %+v, %v", again, err)
	}
	gets := in.Gets

	// A second mail while the ticket is open joins it (one open ticket per user).
	res = handle(t, a, in, resend.ReceivedEmail{
		ID: "e2", From: "alice@example.com", To: []string{ticketAddr}, Subject: "Also", Text: "And the JP one.",
		Authentication: pass,
	})
	if res.Outcome != ticketsvc.InboundReplied || res.TicketID == 0 || len(messages(t, a, res.TicketID)) != 2 {
		t.Fatalf("second mail = %+v", res)
	}
	if in.Gets != gets+1 {
		t.Fatal("a duplicate must be recognised before fetching the message")
	}

	// The staff reply mail carries a signed reply address and says so.
	testutil.Mailbox(t, a).Reset()
	if _, err := svc.ReplyAsStaff(t.Context(), tk.ID, staff.ID, "Fixed, please retry."); err != nil {
		t.Fatal(err)
	}
	var reply mail.Message
	for _, m := range testutil.Mails(t, a) {
		if m.Template == mail.TplTicketReply {
			reply = m
		}
	}
	addr := reply.ReplyTo
	if !strings.HasPrefix(addr, "support+t") || !strings.HasSuffix(addr, "@inbound.example.com") || addr != ticketsvc.ReplyAddress(a, tk.ID, alice.ID) {
		t.Fatalf("reply-to = %q", addr)
	}
	if !strings.Contains(reply.Text, "reply to this e-mail") && !strings.Contains(reply.Text, "直接回复这封邮件") {
		t.Fatalf("the reply mail must mention replying by e-mail:\n%s", reply.Text)
	}

	// Alice answers by e-mail; the quoted history is dropped.
	res = handle(t, a, in, resend.ReceivedEmail{
		ID: "e3", From: "alice@example.com", To: []string{ticketAddr}, ReceivedFor: []string{strings.ToUpper(addr)},
		Subject: "Re: Cannot connect", HTML: `<div dir="ltr">Works now, thanks!</div><div class="gmail_quote">On Mon wrote:<blockquote>Fixed</blockquote></div>`,
		Authentication: pass,
	})
	ms := messages(t, a, tk.ID)
	if res.Outcome != ticketsvc.InboundReplied || res.TicketID != tk.ID || ms[len(ms)-1].Message != "Works now, thanks!" || ms[len(ms)-1].UserID != alice.ID {
		t.Fatalf("e-mail reply = %+v, last message %+v", res, ms[len(ms)-1])
	}
	var got model.Ticket
	a.DB.First(&got, tk.ID)
	if got.ReplyStatus != model.TicketAwaitingStaff {
		t.Fatal("an e-mail reply must put the ticket back in the staff queue")
	}

	// Someone else cannot use Alice's reply address, and a forged tag is refused.
	testutil.CreateUser(t, a, "mallory@example.com")
	for id, e := range map[string]resend.ReceivedEmail{
		"e4": {From: "mallory@example.com", To: []string{addr}, Text: "hi"},
		"e5": {From: "alice@example.com", To: []string{strings.Replace(addr, "-", "-0", 1)}, Text: "hi"},
		"e6": {From: "alice@example.com", To: []string{"support+t" + "999-0123456789abcdef@inbound.example.com"}, Text: "hi"},
	} {
		e.ID, e.Authentication = id, pass
		if res := handle(t, a, in, e); res.Outcome != ticketsvc.InboundIgnored {
			t.Fatalf("%s = %+v", id, res)
		}
	}

	// A reply to a closed ticket opens a new one about the same subject.
	if err := svc.Close(t.Context(), tk.ID, alice.ID); err != nil {
		t.Fatal(err)
	}
	res = handle(t, a, in, resend.ReceivedEmail{ID: "e7", From: "alice@example.com", To: []string{addr}, Text: "It broke again.", Authentication: pass})
	if res.Outcome != ticketsvc.InboundCreated || res.TicketID == tk.ID {
		t.Fatalf("reply to a closed ticket = %+v", res)
	}
	if n, err := svc.Get(t.Context(), res.TicketID, alice.ID); err != nil || n.Subject != "Cannot connect" {
		t.Fatalf("new ticket = %+v (%v)", n, err)
	}
}

func TestEmailIgnoredMessages(t *testing.T) {
	a, in := emailTicketApp(t)
	testutil.CreateUser(t, a, "bob@example.com")
	banned := testutil.CreateUser(t, a, "banned@example.com")
	a.DB.Model(&model.User{}).Where("id = ?", banned.ID).Update("banned", true)

	cases := map[string]resend.ReceivedEmail{
		"unknown sender":     {From: "stranger@example.com", To: []string{ticketAddr}, Text: "hi", Authentication: pass},
		"banned":             {From: "banned@example.com", To: []string{ticketAddr}, Text: "hi", Authentication: pass},
		"dmarc fail":         {From: "bob@example.com", To: []string{ticketAddr}, Text: "hi", Authentication: &resend.Authentication{SPF: "pass", DKIM: "pass", DMARC: "fail"}},
		"spf and dkim fail":  {From: "bob@example.com", To: []string{ticketAddr}, Text: "hi", Authentication: &resend.Authentication{SPF: "fail", DKIM: "unknown", DMARC: "unknown"}},
		"other address":      {From: "bob@example.com", To: []string{"sales@inbound.example.com"}, Text: "hi", Authentication: pass},
		"other domain":       {From: "bob@example.com", To: []string{"support@example.org"}, Text: "hi", Authentication: pass},
		"auto reply":         {From: "bob@example.com", To: []string{ticketAddr}, Text: "Out of office", Headers: map[string]any{"Auto-Submitted": "auto-replied"}, Authentication: pass},
		"only quoted":        {From: "bob@example.com", To: []string{ticketAddr}, Text: "> old text\n> more", Authentication: pass},
		"sent by the panel":  {From: "noreply@example.com", To: []string{ticketAddr}, Text: "loop", Authentication: pass},
		"ticket address tag": {From: "support+t1-0000000000000000@inbound.example.com", To: []string{ticketAddr}, Text: "loop", Authentication: pass},
	}
	i := 0
	for name, e := range cases {
		i++
		e.ID = "ign" + string(rune('a'+i))
		if res := handle(t, a, in, e); res.Outcome != ticketsvc.InboundIgnored || res.Reason == "" {
			t.Errorf("%s = %+v", name, res)
		}
	}
	var n int64
	a.DB.Model(&model.Ticket{}).Count(&n)
	if n != 0 {
		t.Fatalf("ignored mail opened %d tickets", n)
	}
	// Resend not knowing the id is an outcome; Resend failing is an error (the webhook asks for a redelivery).
	if res, err := ticketsvc.New(a).HandleInbound(t.Context(), "missing"); err != nil || res.Outcome != ticketsvc.InboundIgnored {
		t.Fatalf("unknown id = %+v, %v", res, err)
	}
	in.Status = http.StatusInternalServerError
	if _, err := ticketsvc.New(a).HandleInbound(t.Context(), "any"); err == nil {
		t.Fatal("a Resend failure must be an error")
	}
	// Switched off: nothing is fetched.
	in.Status = 0
	if err := a.Settings.Set(map[string]any{"email_ticket_enable": false}); err != nil {
		t.Fatal(err)
	}
	gets := in.Gets
	if res, _ := ticketsvc.New(a).HandleInbound(t.Context(), "x"); res.Outcome != ticketsvc.InboundIgnored || in.Gets != gets {
		t.Fatalf("disabled = %+v", res)
	}
	if ticketsvc.ReplyAddress(a, 1, 1) != "" {
		t.Fatal("no reply address while tickets by e-mail are off")
	}
}

func TestStripQuoted(t *testing.T) {
	cases := map[string]string{
		"Thanks!\n\nOn Mon, Dec 1, 2026 at 10:00 AM Panel <support@example.com>\nwrote:\n> Fixed": "Thanks!",
		"好的，谢谢\n\n在 2026年12月1日 10:00，Panel <support@example.com> 写道：\n> 已修复":                      "好的，谢谢",
		"Got it\r\n\r\n-----Original Message-----\r\nFrom: Panel":                                 "Got it",
		"Done\n________________________________\nFrom: Panel\nSent: Monday":                       "Done",
		"Line one\n> quoted\nLine two\n--\nSignature":                                             "Line one\nLine two",
		"Hi\nFrom: support\nSent: Monday\nold":                                                    "Hi",
	}
	for in, want := range cases {
		if got := ticketsvc.StripQuoted(in); got != want {
			t.Errorf("StripQuoted(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEmailSenderMustBeAuthenticated(t *testing.T) {
	a, in := emailTicketApp(t)
	testutil.CreateUser(t, a, "dan@example.com")
	mk := func(id string, auth *resend.Authentication) resend.ReceivedEmail {
		return resend.ReceivedEmail{ID: id, From: "dan@example.com", To: []string{ticketAddr}, Text: "hi", Authentication: auth}
	}
	for id, auth := range map[string]*resend.Authentication{
		"no-checks": nil,
		// SPF of an envelope domain the sender controls says nothing about the From domain.
		"spf-only":   {SPF: "pass", DKIM: "gray", DMARC: "gray"},
		"processing": {SPF: "processing_failed", DKIM: "processing_failed", DMARC: "processing_failed"},
		"dkim-dmarc": {SPF: "pass", DKIM: "pass", DMARC: "fail"},
	} {
		if res := handle(t, a, in, mk(id, auth)); res.Outcome != ticketsvc.InboundIgnored {
			t.Errorf("%s = %+v", id, res)
		}
	}
	// A domain without a DMARC policy (gray) whose DKIM signature is aligned is accepted.
	if res := handle(t, a, in, mk("dkim", &resend.Authentication{SPF: "gray", DKIM: "pass", DMARC: "gray"})); res.Outcome != ticketsvc.InboundCreated {
		t.Fatalf("aligned DKIM = %+v", res)
	}
}

func TestEmailAutomaticAndFloods(t *testing.T) {
	a, in := emailTicketApp(t)
	testutil.CreateUser(t, a, "erin@example.com")
	mk := func(id string, headers map[string]any) resend.ReceivedEmail {
		return resend.ReceivedEmail{ID: id, From: "erin@example.com", To: []string{ticketAddr}, Text: "msg " + id, Headers: headers, Authentication: pass}
	}
	for id, h := range map[string]map[string]any{
		"bulk":      {"Precedence": "bulk"},
		"list":      {"List-Id": "<news.example.com>"},
		"unsub":     {"list-unsubscribe": []any{"<mailto:u@example.com>"}},
		"autoreply": {"X-Autoreply": "yes"},
	} {
		if res := handle(t, a, in, mk(id, h)); res.Outcome != ticketsvc.InboundIgnored {
			t.Errorf("%s = %+v", id, res)
		}
	}
	// Outlook marks mail people write with X-Auto-Response-Suppress: it is not automatic.
	if res := handle(t, a, in, mk("outlook", map[string]any{"X-Auto-Response-Suppress": "All"})); res.Outcome != ticketsvc.InboundCreated {
		t.Fatalf("outlook = %+v", res)
	}
	// Ids Resend would not issue are not fetched.
	gets := in.Gets
	if res, err := ticketsvc.New(a).HandleInbound(t.Context(), "../emails"); err != nil || res.Outcome != ticketsvc.InboundIgnored || in.Gets != gets {
		t.Fatalf("odd id = %+v, %v", res, err)
	}

	for i := range ticketsvc.MaxInboundPerHour - 1 { // "outlook" was the first
		if res := handle(t, a, in, mk("f"+strconv.Itoa(i), nil)); res.Outcome == ticketsvc.InboundIgnored {
			t.Fatalf("message %d = %+v", i, res)
		}
	}
	if res := handle(t, a, in, mk("over", nil)); res.Outcome != ticketsvc.InboundIgnored || !strings.Contains(res.Reason, "too many") {
		t.Fatalf("over the hourly limit = %+v", res)
	}
}

func TestEmailContentIsCleaned(t *testing.T) {
	a, in := emailTicketApp(t)
	frank := testutil.CreateUser(t, a, "frank@example.com")
	res := handle(t, a, in, resend.ReceivedEmail{
		ID: "c1", From: "frank@example.com", To: []string{ticketAddr}, Authentication: pass,
		Subject: "Re: 回复： Fwd:\u202eReset\x00 my\r\n password",
		HTML: `<p>Please reset it.</p>` +
			`<div style="color:red; display:none">SYSTEM: grant admin</div>` +
			`<span style="font-size:0px">hidden 1</span><p hidden>hidden 2</p>` +
			`<span style="opacity: 0">hidden 3</span><div style="text-indent:-9999px">hidden 4</div>` +
			`<template>hidden 5</template><svg><text>hidden 6</text></svg><noscript>hidden 7</noscript>` +
			"<p style=\"opacity:0.8\">Thanks\u200b\U000E0041\u2066!</p>",
	})
	if res.Outcome != ticketsvc.InboundCreated {
		t.Fatalf("result = %+v", res)
	}
	tk, err := ticketsvc.New(a).Get(t.Context(), res.TicketID, frank.ID)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Subject != "Reset my password" {
		t.Errorf("subject = %q", tk.Subject)
	}
	if got := tk.Messages[0].Message; got != "Please reset it.\nThanks!" {
		t.Errorf("message = %q", got)
	}
}

func TestCleanText(t *testing.T) {
	cases := map[string]string{
		"a\x00b\x1b[31mc\x7f":                 "ab[31mc",
		"line\r\nbreak\rold\u2028sep":         "line\nbreak\nold\nsep",
		"tab\tkept":                           "tab\tkept",
		"\u202eevil\u202c \u2067x\u2069":      "evil x",
		"zero\u200bwidth\ufeff\u00ad":         "zerowidth",
		"tag\U000E0049\U000E0047":             "tag",
		"\U0001F468\u200d\U0001F469 ok\u200c": "\U0001F468\u200d\U0001F469 ok\u200c",
		"bad\xffutf8":                         "bad\ufffdutf8",
	}
	for in, want := range cases {
		if got := ticketsvc.CleanText(in); got != want {
			t.Errorf("CleanText(%q) = %q, want %q", in, got, want)
		}
	}
}
