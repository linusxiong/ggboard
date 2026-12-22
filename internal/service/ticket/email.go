package ticket

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	netmail "net/mail"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/mail/resend"
	"github.com/linusxiong/ggboard/internal/model"
	usersvc "github.com/linusxiong/ggboard/internal/service/user"
)

// Tickets by e-mail. With email_ticket_enable, mail that Resend receives for email_ticket_address reaches
// HandleInbound through the email.received webhook:
//
//   - mail to the address itself opens a ticket for the registered user it comes from (or joins the user's open
//     ticket: one open ticket per user);
//   - ticket mail to the owner carries the reply address local+t<id>-<sig>@domain (ReplyAddress), and a reply to it
//     is added to ticket <id> when it comes from the ticket's owner. sig is an HMAC of the ticket and its owner, so
//     the address of one ticket cannot be turned into another's.
//
// A received message is untrusted input, checked before anything is filed:
//
//   - the sender is the From address, so its domain must vouch for it: DMARC pass or an aligned DKIM signature
//     (unauthenticated). SPF alone only checks the envelope sender, and a message without Resend's checks is refused;
//   - automatic mail (Auto-Submitted, Precedence bulk/junk/list, mailing lists, autoresponders) is ignored, so two
//     robots cannot answer each other forever;
//   - each user files at most MaxInboundPerHour messages an hour;
//   - only the new text is kept (quoted history and the signature are cut, HTML becomes text without the content a
//     reader cannot see: hidden elements, scripts, styles, embedded documents), cleaned of control and invisible
//     format characters (bidirectional overrides, zero-width characters, tag characters) and limited to
//     MaxMessageLen. Messages are stored and shown as plain text, never as HTML.

// Inbound outcomes.
const (
	InboundCreated   = "created"
	InboundReplied   = "replied"
	InboundDuplicate = "duplicate"
	InboundIgnored   = "ignored"
)

// InboundResult is what HandleInbound did with a received message.
type InboundResult struct {
	Outcome  string `json:"outcome"`
	TicketID uint64 `json:"ticket_id,omitempty"`
	Reason   string `json:"reason,omitempty"` // why it was ignored
}

func ignored(reason string) InboundResult {
	return InboundResult{Outcome: InboundIgnored, Reason: reason}
}

// EmailEnabled reports whether tickets by e-mail are on and configured (the webhook secret included: without it no
// delivery can be verified, so mail does not offer a reply address yet).
func EmailEnabled(a *app.App) bool {
	_, _, ok := ticketAddress(a)
	return ok && a.Settings.Bool("email_ticket_enable") && strings.TrimSpace(a.Settings.String("resend_webhook_secret")) != ""
}

// ticketAddress splits email_ticket_address into its local part and domain (lower case).
func ticketAddress(a *app.App) (local, domain string, ok bool) {
	addr := strings.ToLower(strings.TrimSpace(a.Settings.String("email_ticket_address")))
	local, domain, ok = strings.Cut(addr, "@")
	return local, domain, ok && local != "" && domain != "" && !strings.Contains(local, "+")
}

// ReplyAddress returns the reply address of mail about ticket id of userID, "" while tickets by e-mail are off.
func ReplyAddress(a *app.App, id, userID uint64) string {
	if !EmailEnabled(a) {
		return ""
	}
	local, domain, _ := ticketAddress(a)
	return fmt.Sprintf("%s+t%d-%s@%s", local, id, replySig(a, id, userID), domain)
}

// replySig is 64 bits of HMAC-SHA256(JWT secret, ticket id, owner id), hex.
func replySig(a *app.App, id, userID uint64) string {
	mac := hmac.New(sha256.New, []byte(a.Cfg.JWT.Secret))
	_, _ = fmt.Fprintf(mac, "ggboard ticket reply address\x00%d\x00%d", id, userID)
	return hex.EncodeToString(mac.Sum(nil))[:16]
}

var (
	replyTag = regexp.MustCompile(`^t([0-9]{1,19})-([0-9a-f]{16})$`)
	emailIDs = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// MaxInboundPerHour is how many received messages one user may file in an hour; more are ignored.
const MaxInboundPerHour = 20

// Received content beyond these sizes (bytes) is not read: the message itself is limited to MaxMessageLen.
const (
	maxInboundText = 256 << 10
	maxInboundHTML = 1 << 20
)

// HandleInbound files the message Resend received as emailID: it is read with GET /emails/receiving/{id} and added
// as a new ticket or a reply. A message filed before (a redelivered webhook) is InboundDuplicate. The error is
// for failures worth a redelivery (Resend or the database unavailable); everything else is an outcome.
func (s *Service) HandleInbound(ctx context.Context, emailID string) (InboundResult, error) {
	if !EmailEnabled(s.a) {
		return ignored("tickets by e-mail are off"), nil
	}
	if !emailIDs.MatchString(emailID) {
		return ignored("invalid email id"), nil
	}
	if dup, err := s.filed(ctx, emailID); err != nil || dup {
		return InboundResult{Outcome: InboundDuplicate}, err
	}
	c := resend.Client{APIKey: strings.TrimSpace(s.a.Settings.String("resend_api_key"))}
	e, err := c.Received(ctx, emailID)
	if err != nil {
		var re *resend.Error
		if errors.As(err, &re) && re.Status == http.StatusNotFound {
			return ignored("unknown email id"), nil
		}
		return InboundResult{}, err
	}
	e.ID = emailID
	return s.fileInbound(ctx, e)
}

// filed reports whether a ticket message already came from emailID.
func (s *Service) filed(ctx context.Context, emailID string) (bool, error) {
	var n int64
	err := s.a.DB.WithContext(ctx).Model(&model.TicketMessage{}).Where("mail_id = ?", emailID).Count(&n).Error
	return n > 0, err
}

// fileInbound adds the received message e to the tickets.
func (s *Service) fileInbound(ctx context.Context, e *resend.ReceivedEmail) (InboundResult, error) {
	local, domain, ok := ticketAddress(s.a)
	if !ok {
		return ignored("tickets by e-mail are off"), nil
	}
	tag, addressed := "", false
	for _, rcpt := range concat(e.ReceivedFor, e.To, e.CC) {
		l, d, ok := strings.Cut(strings.ToLower(bareAddress(rcpt)), "@")
		if !ok || d != domain {
			continue
		}
		base, t, tagged := strings.Cut(l, "+")
		if base != local {
			continue
		}
		addressed = true
		if tagged {
			tag = t
			break
		}
	}
	if !addressed {
		return ignored("not addressed to the ticket address"), nil
	}
	from := usersvc.NormalizeEmail(bareAddress(e.From))
	if from == "" || strings.HasSuffix(from, "@"+domain) && (from == local+"@"+domain || strings.HasPrefix(from, local+"+")) ||
		from == usersvc.NormalizeEmail(s.a.Settings.String("email_from_address")) {
		return ignored("sent by the panel"), nil
	}
	if automatic(e) {
		return ignored("automatic message"), nil
	}
	if reason := unauthenticated(e.Authentication); reason != "" {
		return ignored(reason), nil
	}
	var owner model.User
	if err := s.a.DB.WithContext(ctx).Select("id", "email", "banned").Where("email = ?", from).First(&owner).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ignored("sender is not a user"), nil
		}
		return InboundResult{}, err
	}
	if owner.Banned {
		return ignored("sender is banned"), nil
	}
	var recent int64
	if err := s.a.DB.WithContext(ctx).Model(&model.TicketMessage{}).
		Where("user_id = ? AND mail_id IS NOT NULL AND created_at > ?", owner.ID, time.Now().Add(-time.Hour)).
		Count(&recent).Error; err != nil {
		return InboundResult{}, err
	}
	if recent >= MaxInboundPerHour {
		return ignored("too many messages from the sender"), nil
	}
	body := inboundBody(e)
	if body == "" {
		return ignored("empty message"), nil
	}
	mailID := e.ID
	subject := inboundSubject(e.Subject)

	if tag != "" {
		m := replyTag.FindStringSubmatch(tag)
		if m == nil {
			return ignored("invalid reply address"), nil
		}
		id, err := strconv.ParseUint(m[1], 10, 64)
		if err != nil {
			return ignored("invalid reply address"), nil //nolint:nilerr // too large a number is the sender's mistake, not a failure
		}
		var t model.Ticket
		if err := s.a.DB.WithContext(ctx).Select("id", "user_id", "subject", "status").Where("id = ?", id).First(&t).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ignored("invalid reply address"), nil
			}
			return InboundResult{}, err
		}
		if !hmac.Equal([]byte(m[2]), []byte(replySig(s.a, t.ID, t.UserID))) {
			return ignored("invalid reply address"), nil
		}
		if t.UserID != owner.ID {
			return ignored("sender is not the ticket owner"), nil
		}
		if t.Status != model.TicketStatusClosed {
			_, err := s.replyAsOwner(ctx, t.ID, owner.ID, nil, body, &mailID)
			if err == nil {
				return InboundResult{Outcome: InboundReplied, TicketID: t.ID}, nil
			}
			if !errors.Is(err, ErrClosed) {
				return s.inboundErr(err)
			}
		}
		subject = t.Subject // a reply to a closed ticket opens a new one about the same subject
	}
	return s.openFromEmail(ctx, owner.ID, subject, body, mailID)
}

// openFromEmail opens a ticket for userID, or adds the message to the user's open ticket.
func (s *Service) openFromEmail(ctx context.Context, userID uint64, subject, body, mailID string) (InboundResult, error) {
	subject = clipRunes(strings.Join(strings.Fields(subject), " "), MaxSubjectLen)
	if subject == "" {
		subject = "(no subject)"
	}
	t, err := s.createNotify(ctx, userID, subject, model.TicketLevelLow, body, &mailID)
	if err == nil {
		return InboundResult{Outcome: InboundCreated, TicketID: t.ID}, nil
	}
	if !errors.Is(err, ErrOpenExists) {
		return s.inboundErr(err)
	}
	var open model.Ticket
	if err := s.a.DB.WithContext(ctx).Select("id").Where("user_id = ? AND status = ?", userID, model.TicketStatusOpen).
		Order("id DESC").First(&open).Error; err != nil {
		return s.inboundErr(err) // closed in between: the redelivery opens a new one
	}
	if _, err := s.replyAsOwner(ctx, open.ID, userID, nil, body, &mailID); err != nil {
		return s.inboundErr(err)
	}
	return InboundResult{Outcome: InboundReplied, TicketID: open.ID}, nil
}

// inboundErr turns a concurrent filing of the same message (unique mail_id) into InboundDuplicate.
func (s *Service) inboundErr(err error) (InboundResult, error) {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return InboundResult{Outcome: InboundDuplicate}, nil
	}
	return InboundResult{}, err
}

// unauthenticated returns why Resend's sender checks do not vouch for the From address ("" when they do). The From
// domain must pass DMARC or sign the message with DKIM: Resend reports dkim "pass" only for a signature of the From
// domain ("gray" for another domain's), while SPF checks the envelope sender, which anyone can align with a domain
// of their own. A domain without a DMARC policy (or p=none) is reported "gray", so DKIM decides for it.
func unauthenticated(a *resend.Authentication) string {
	switch {
	case a == nil:
		return "sender checks missing"
	case strings.EqualFold(a.DMARC, "fail"):
		return "sender failed DMARC"
	case strings.EqualFold(a.DMARC, "pass"), strings.EqualFold(a.DKIM, "pass"):
		return ""
	}
	return "sender not authenticated (no DMARC or DKIM pass)"
}

// automatic reports whether e was sent by a program rather than a person: an auto-reply (RFC 3834 Auto-Submitted,
// the X-Autoreply family), bulk or list mail.
func automatic(e *resend.ReceivedEmail) bool {
	if v := strings.ToLower(strings.TrimSpace(e.Header("auto-submitted"))); v != "" && v != "no" {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(e.Header("precedence"))) {
	case "bulk", "junk", "list", "auto_reply":
		return true
	}
	// X-Auto-Response-Suppress is not among them: it asks the recipient not to answer automatically, and Outlook
	// sets it on mail people write.
	for _, h := range []string{"list-id", "list-unsubscribe", "x-autoreply", "x-autorespond"} {
		if strings.TrimSpace(e.Header(h)) != "" {
			return true
		}
	}
	return false
}

func concat(lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// bareAddress returns the address of "Name <a@b>" (or s itself when it does not parse).
func bareAddress(s string) string {
	if a, err := netmail.ParseAddress(s); err == nil {
		return a.Address
	}
	return strings.Trim(strings.TrimSpace(s), "<>")
}

func clipRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// inboundBody is the new text of a received message: the text part (or the HTML part as text) without the quoted
// history, cleaned (CleanText), trimmed and limited to MaxMessageLen.
func inboundBody(e *resend.ReceivedEmail) string {
	text := clipBytes(e.Text, maxInboundText)
	if strings.TrimSpace(text) == "" {
		text = htmlText(clipBytes(e.HTML, maxInboundHTML))
	}
	return clipRunes(strings.TrimSpace(collapseBlank(StripQuoted(CleanText(text)))), MaxMessageLen)
}

// replyPrefix matches the reply and forward prefixes of a subject ("Re: Fwd: 回复：").
var replyPrefix = regexp.MustCompile(`^(?i:(re|fw|fwd|aw|wg|sv|vs|回复|答复|回覆|转发|轉寄)\s*(\[[0-9]+\])?\s*[:：]\s*)+`)

// inboundSubject is the ticket subject of a received message: cleaned, on one line, without reply prefixes.
func inboundSubject(subject string) string {
	subject = strings.Join(strings.Fields(CleanText(subject)), " ")
	return strings.TrimSpace(replyPrefix.ReplaceAllString(subject, ""))
}

// CleanText makes received text safe to store and show as plain text: invalid UTF-8 is replaced, line breaks become
// "\n", and control characters (but "\n" and "\t") and invisible format characters are removed. The latter can
// make a text read differently from what it holds (bidirectional overrides and isolates), hide content from the
// reader (zero-width characters, U+E0000 tag characters) or break the database (NUL). The joiners U+200C and U+200D
// stay: scripts and emoji sequences need them.
func CleanText(s string) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	var b strings.Builder
	b.Grow(len(s))
	for i, r := range s {
		switch {
		case r == '\r':
			if !strings.HasPrefix(s[i+1:], "\n") {
				b.WriteByte('\n')
			}
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\u2028' || r == '\u2029' || r == '\u0085':
			b.WriteByte('\n')
		case r == '\u200c' || r == '\u200d':
			b.WriteRune(r)
		case unicode.IsControl(r), unicode.Is(unicode.Cf, r), r >= 0xE0100 && r <= 0xE01EF: // + variation selectors supplement
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// clipBytes cuts s to at most n bytes, on a rune boundary.
func clipBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// quoteMarkers start the quoted history that mail clients put under a reply.
var quoteMarkers = []*regexp.Regexp{
	regexp.MustCompile(`(?m)^[ \t]*On [^\n]{1,300}?(\n[^\n]{0,200}?)?wrote:[ \t]*$`),               // Gmail, Apple Mail, Thunderbird (en)
	regexp.MustCompile(`(?m)^[ \t]*在 ?[^\n]{1,300}?(\n[^\n]{0,200}?)?写道[:：][ \t]*$`),               // Apple Mail, Gmail (zh)
	regexp.MustCompile(`(?m)^[ \t]*[0-9]{4}年[^\n]{1,200}?写道[:：][ \t]*$`),                           // Gmail (zh)
	regexp.MustCompile(`(?mi)^[ \t]*-{2,}[ \t]*(Original Message|原始邮件|原始郵件)[ \t]*-{2,}[ \t]*$`),    // Outlook, Foxmail
	regexp.MustCompile(`(?m)^[ \t]*_{20,}[ \t]*$`),                                                 // Outlook (separator line)
	regexp.MustCompile(`(?mi)^[ \t]*(From|发件人|寄件者)[:：][^\n]*\n[ \t]*(Sent|Date|发送时间|日期|寄件日期)[:：]`), // Outlook header block
}

// StripQuoted removes the quoted history (the part after a client's reply marker, and "> " lines), the signature
// after "-- " and surrounding blank lines from the text of a reply.
func StripQuoted(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	cut := len(text)
	for _, re := range quoteMarkers {
		if loc := re.FindStringIndex(text); loc != nil && loc[0] < cut {
			cut = loc[0]
		}
	}
	text = text[:cut]
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, l := range lines {
		if l == "-- " || l == "--" {
			break // signature delimiter (RFC 3676 §4.3; some clients drop the space)
		}
		if strings.HasPrefix(strings.TrimLeft(l, " \t"), ">") {
			continue
		}
		out = append(out, strings.TrimRight(l, " \t"))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// htmlText renders an HTML body as plain text: block elements become line breaks, quoted history (blockquote and
// the quote containers of Gmail, Outlook and Apple Mail), scripts and styles are dropped.
func htmlText(src string) string {
	if src == "" {
		return ""
	}
	z := xhtml.NewTokenizer(strings.NewReader(src))
	var b strings.Builder
	skip := 0 // depth inside a skipped element
	var skipTag atom.Atom
	newline := func() {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
	}
	for {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			return strings.TrimSpace(collapseBlank(b.String()))
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			tok := z.Token()
			if skip > 0 {
				if tok.DataAtom == skipTag && tt == xhtml.StartTagToken {
					skip++
				}
				continue
			}
			if quoted(tok) && tt == xhtml.StartTagToken {
				skip, skipTag = 1, tok.DataAtom
				continue
			}
			switch tok.DataAtom {
			case atom.Br:
				b.WriteByte('\n')
			case atom.P, atom.Div, atom.Li, atom.Tr, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Pre, atom.Table:
				newline()
			}
		case xhtml.EndTagToken:
			tok := z.Token()
			if skip > 0 {
				if tok.DataAtom == skipTag {
					skip--
				}
				continue
			}
			switch tok.DataAtom {
			case atom.P, atom.Div, atom.Li, atom.Tr, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Pre, atom.Table:
				newline()
			}
		case xhtml.TextToken:
			if skip == 0 {
				b.WriteString(strings.ReplaceAll(string(z.Text()), "\u00a0", " "))
			}
		}
	}
}

// quoted reports whether tok starts an element to leave out of the text: quoted history, content that is not text
// (scripts, styles, embedded documents and graphics, templates) and content a reader of the mail cannot see.
func quoted(tok xhtml.Token) bool {
	switch tok.DataAtom {
	case atom.Blockquote, atom.Script, atom.Style, atom.Head, atom.Title, atom.Template, atom.Noscript, atom.Svg,
		atom.Math, atom.Iframe, atom.Object, atom.Embed, atom.Noembed, atom.Noframes, atom.Select, atom.Textarea:
		return true
	}
	for _, a := range tok.Attr {
		v := strings.ToLower(a.Val)
		switch {
		case a.Key == "class" && (strings.Contains(v, "gmail_quote") || strings.Contains(v, "yahoo_quoted")),
			a.Key == "id" && (v == "divrplyfwdmsg" || v == "appendonsend" || strings.HasPrefix(v, "reply-intro")),
			a.Key == "hidden",
			a.Key == "style" && hiddenStyle(v):
			return true
		}
	}
	return false
}

// invisible matches style declarations that hide an element's text: not displayed, invisible, transparent, in a
// zero-size font, or moved off screen.
var invisible = regexp.MustCompile(`(?:^|;)\s*(?:display\s*:\s*none|visibility\s*:\s*(?:hidden|collapse)|opacity\s*:\s*(?:0+(?:\.0*)?|\.0+)\s*(?:;|$|!)|` +
	`font-size\s*:\s*0+(?:\.0*)?(?:px|pt|em|rem|%)?\s*(?:;|$|!)|` +
	`(?:text-indent|left|top|margin-left)\s*:\s*-[0-9]{4,})`)

// hiddenStyle reports whether the inline style s (lower case) hides the element.
func hiddenStyle(s string) bool {
	return invisible.MatchString(strings.ReplaceAll(s, "\n", " "))
}

var blankLines = regexp.MustCompile(`\n[ \t]*\n([ \t]*\n)+`)

func collapseBlank(s string) string { return blankLines.ReplaceAllString(s, "\n\n") }
