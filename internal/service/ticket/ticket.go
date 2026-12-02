// Package ticket implements support tickets: creation (one open ticket per user, as in Xboard), replies by the
// owner and by staff, closing, filtered listing and the reply e-mail sent to the owner.
package ticket

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/mail"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/notify"
)

// Errors.
var (
	ErrNotFound       = errors.New("ticket: not found")
	ErrOpenExists     = errors.New("ticket: the user already has an open ticket")
	ErrClosed         = errors.New("ticket: ticket is closed")
	ErrSessionExpired = errors.New("ticket: session expired")
)

// NotifyThrottle is the minimum delay between two reply e-mails for the same ticket, and between two alerts to
// administrators about its owner's replies. A reply from the other side resets it, so every answer to a new message
// is notified while a burst of messages from one side sends one.
const NotifyThrottle = 30 * time.Minute

// Limits on user input (characters).
const (
	MaxSubjectLen = 255
	MaxMessageLen = 10000
)

// Service is cheap to construct: ticket.New(a) per request is fine.
type Service struct{ a *app.App }

// New returns a Service bound to a.
func New(a *app.App) *Service { return &Service{a: a} }

// LockOwner serializes a ticket operation with account changes and checks the authenticated snapshot.
func LockOwner(tx *gorm.DB, session *model.User) (*model.User, error) {
	if session == nil || session.UUID == "" {
		return nil, ErrSessionExpired
	}
	if err := tx.Model(&model.User{}).Where("id = ?", session.ID).
		UpdateColumn("password_version", gorm.Expr("password_version")).Error; err != nil {
		return nil, err
	}
	var owner model.User
	if err := tx.Select("id", "uuid", "email", "password_version", "banned").Where("id = ?", session.ID).First(&owner).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrSessionExpired
		}
		return nil, err
	}
	if owner.UUID != session.UUID || owner.Email != session.Email || owner.PasswordVersion != session.PasswordVersion || owner.Banned {
		return nil, ErrSessionExpired
	}
	return &owner, nil
}

// Create opens a ticket with its first message for userID. It returns ErrOpenExists when the user still has an
// open ticket (Xboard rule: one open ticket per user). The new ticket awaits a staff reply; administrators are
// notified (ticket_new).
func (s *Service) Create(ctx context.Context, userID uint64, subject string, level model.TicketLevel, message string) (*model.Ticket, error) {
	return s.createNotify(ctx, userID, subject, level, message, nil)
}

// createNotify is Create recording mailID (the received e-mail of tickets by e-mail) on the first message.
func (s *Service) createNotify(ctx context.Context, userID uint64, subject string, level model.TicketLevel, message string, mailID *string) (*model.Ticket, error) {
	t, email, err := s.create(ctx, userID, nil, subject, level, message, mailID)
	if err != nil {
		return nil, err
	}
	notify.Emit(s.a, notify.TicketNew(s.a, notify.Ticket{
		ID: t.ID, UserID: userID, Email: email, Subject: subject, Level: int(level), Message: message,
	}))
	return t, nil
}

// CreateForOwner opens a ticket only for the account instance that passed authentication.
func (s *Service) CreateForOwner(ctx context.Context, session *model.User, subject string, level model.TicketLevel, message string) (*model.Ticket, error) {
	if session == nil || session.UUID == "" {
		return nil, ErrSessionExpired
	}
	t, email, err := s.create(ctx, session.ID, session, subject, level, message, nil)
	if err != nil {
		return nil, err
	}
	notify.Emit(s.a, notify.TicketNew(s.a, notify.Ticket{
		ID: t.ID, UserID: session.ID, Email: email, Subject: subject, Level: int(level), Message: message,
	}))
	return t, nil
}

// CreateSystem is Create for tickets the panel opens on the user's behalf: the caller sends its own notification,
// so no ticket_new is emitted.
func (s *Service) CreateSystem(ctx context.Context, userID uint64, subject string, level model.TicketLevel, message string) (*model.Ticket, error) {
	t, _, err := s.create(ctx, userID, nil, subject, level, message, nil)
	return t, err
}

// CreateWithin opens a ticket of kind for userID inside the caller's transaction tx, which must already hold the
// owner's row lock (LockOwner or an equivalent): the caller's checks and the one-open-ticket rule then see the same
// state as the insert. It returns ErrOpenExists like Create and emits nothing; the caller notifies after commit.
func CreateWithin(tx *gorm.DB, userID uint64, kind model.TicketKind, subject string, level model.TicketLevel, message string) (*model.Ticket, error) {
	t, err := insert(tx, userID, kind, subject, level, message, nil)
	return t, wrap(err)
}

func (s *Service) create(ctx context.Context, userID uint64, session *model.User, subject string, level model.TicketLevel, message string, mailID *string) (*model.Ticket, string, error) {
	var (
		t     *model.Ticket
		owner model.User
	)
	err := s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if session != nil {
			current, err := LockOwner(tx, session)
			if err != nil {
				return err
			}
			owner = *current
		} else if err := tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
			Select("id", "uuid", "email", "password_version", "banned").Where("id = ?", userID).First(&owner).Error; err != nil {
			return err
		}
		var err error
		t, err = insert(tx, userID, model.TicketKindSupport, subject, level, message, mailID)
		return err
	})
	if err != nil {
		return nil, "", wrap(err)
	}
	return t, owner.Email, nil
}

// insert applies the one-open-ticket rule and stores the ticket with its first message, in tx under the owner's lock.
func insert(tx *gorm.DB, userID uint64, kind model.TicketKind, subject string, level model.TicketLevel, message string, mailID *string) (*model.Ticket, error) {
	var open int64
	if err := tx.Model(&model.Ticket{}).
		Where(map[string]any{"user_id": userID, "status": model.TicketStatusOpen}).
		Count(&open).Error; err != nil {
		return nil, err
	}
	if open > 0 {
		return nil, ErrOpenExists
	}
	t := &model.Ticket{
		UserID:          userID,
		Subject:         subject,
		Level:           level,
		Kind:            kind,
		Status:          model.TicketStatusOpen,
		ReplyStatus:     model.TicketAwaitingStaff,
		LastReplyUserID: &userID,
	}
	if err := tx.Create(t).Error; err != nil {
		return nil, err
	}
	m := model.TicketMessage{TicketID: t.ID, UserID: userID, Message: message, MailID: mailID}
	if err := tx.Create(&m).Error; err != nil {
		return nil, err
	}
	t.Messages = []model.TicketMessage{m}
	return t, nil
}

// Get loads a ticket with its messages (oldest first). ownerID, when non-zero, restricts the lookup to tickets
// of that user (ErrNotFound otherwise).
func (s *Service) Get(ctx context.Context, id, ownerID uint64) (*model.Ticket, error) {
	return s.get(s.a.DB.WithContext(ctx), id, ownerID)
}

// GetWithDB reads a ticket in the caller's authorization transaction.
func (s *Service) GetWithDB(db *gorm.DB, id, ownerID uint64) (*model.Ticket, error) {
	return s.get(db, id, ownerID)
}

// GetForOwner reads a ticket and its messages while the authenticated account still owns them.
func (s *Service) GetForOwner(ctx context.Context, id uint64, session *model.User) (*model.Ticket, error) {
	var t *model.Ticket
	err := s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := LockOwner(tx, session); err != nil {
			return err
		}
		var err error
		t, err = s.get(tx, id, session.ID)
		return err
	})
	return t, wrap(err)
}

func (s *Service) get(db *gorm.DB, id, ownerID uint64) (*model.Ticket, error) {
	q := db.Preload("Messages", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).Where("id = ?", id)
	if ownerID != 0 {
		q = q.Where("user_id = ?", ownerID)
	}
	var t model.Ticket
	if err := q.First(&t).Error; err != nil {
		return nil, wrap(err)
	}
	return &t, nil
}

// ReplyAsOwner appends a message by the ticket owner. The ticket then awaits a staff reply and administrators are
// alerted (ticket_user_reply, see NotifyThrottle). Closed tickets
// cannot be replied to (ErrClosed); tickets of other users are ErrNotFound.
func (s *Service) ReplyAsOwner(ctx context.Context, id, userID uint64, message string) (*model.Ticket, error) {
	return s.replyAsOwner(ctx, id, userID, nil, message, nil)
}

// ReplyForOwner appends a reply only while the authenticated account snapshot remains current.
func (s *Service) ReplyForOwner(ctx context.Context, id uint64, session *model.User, message string) (*model.Ticket, error) {
	if session == nil || session.UUID == "" {
		return nil, ErrSessionExpired
	}
	return s.replyAsOwner(ctx, id, session.ID, session, message, nil)
}

func (s *Service) replyAsOwner(ctx context.Context, id, userID uint64, session *model.User, message string, mailID *string) (*model.Ticket, error) {
	var out, replied *model.Ticket
	err := s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if session != nil {
			if _, err := LockOwner(tx, session); err != nil {
				return err
			}
		}
		t, err := s.lock(tx, id)
		if err != nil {
			return err
		}
		if t.UserID != userID {
			return ErrNotFound
		}
		if t.Status == model.TicketStatusClosed {
			return ErrClosed
		}
		if err := addMessage(tx, t, userID, message, mailID, map[string]any{
			"reply_status":       model.TicketAwaitingStaff,
			"last_reply_user_id": userID,
		}); err != nil {
			return err
		}
		replied = t
		if session != nil {
			out, err = s.get(tx, id, userID)
			return err
		}
		return nil
	})
	if err != nil {
		return nil, wrap(err)
	}
	s.a.KV.Delete(notifyKey(id))
	s.notifyStaff(ctx, replied, message)
	if session != nil {
		return out, nil
	}
	return s.Get(ctx, id, userID)
}

// ReplyAsStaff appends a staff message: the ticket is (re)opened and marked replied, and the owner is e-mailed
// (see NotifyThrottle) and notified (ticket_reply, every reply). A staff member answering their own ticket
// counts as an owner reply.
func (s *Service) ReplyAsStaff(ctx context.Context, id, staffID uint64, message string) (*model.Ticket, error) {
	var t *model.Ticket
	err := s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		if t, err = s.lock(tx, id); err != nil {
			return err
		}
		reply := model.TicketReplied
		if staffID == t.UserID {
			reply = model.TicketAwaitingStaff
		}
		return addMessage(tx, t, staffID, message, nil, map[string]any{
			"status":             model.TicketStatusOpen,
			"reply_status":       reply,
			"last_reply_user_id": staffID,
		})
	})
	if err != nil {
		return nil, wrap(err)
	}
	if staffID != t.UserID {
		s.a.KV.Delete(staffNotifyKey(t.ID))
		s.notify(ctx, t, message)
		notify.Emit(s.a, notify.TicketReply(s.a, notify.Ticket{
			ID: t.ID, UserID: t.UserID, Subject: t.Subject, Level: int(t.Level), Message: message,
		}))
	}
	return s.Get(ctx, id, 0)
}

// ReplyAsStaffIf checks the live staff role in the reply transaction and captures the response there.
func (s *Service) ReplyAsStaffIf(ctx context.Context, id, staffID uint64, message string, authorize func(*gorm.DB) error) (*model.Ticket, string, error) {
	var t *model.Ticket
	var email string
	err := s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := authorize(tx); err != nil {
			return err
		}
		var err error
		if t, err = s.lock(tx, id); err != nil {
			return err
		}
		reply := model.TicketReplied
		if staffID == t.UserID {
			reply = model.TicketAwaitingStaff
		}
		if err := addMessage(tx, t, staffID, message, nil, map[string]any{
			"status": model.TicketStatusOpen, "reply_status": reply, "last_reply_user_id": staffID,
		}); err != nil {
			return err
		}
		if t, err = s.get(tx, id, 0); err != nil {
			return err
		}
		var owner model.User
		if err := tx.Select("email").First(&owner, t.UserID).Error; err != nil {
			return err
		}
		email = owner.Email
		return nil
	})
	if err != nil {
		return nil, "", wrap(err)
	}
	if staffID != t.UserID {
		s.a.KV.Delete(staffNotifyKey(t.ID))
		s.notify(ctx, t, message)
		notify.Emit(s.a, notify.TicketReply(s.a, notify.Ticket{
			ID: t.ID, UserID: t.UserID, Subject: t.Subject, Level: int(t.Level), Message: message,
		}))
	}
	return t, email, nil
}

// Close closes a ticket (idempotent). ownerID, when non-zero, restricts it to that user's tickets.
func (s *Service) Close(ctx context.Context, id, ownerID uint64) error {
	q := s.a.DB.WithContext(ctx).Model(&model.Ticket{}).Where("id = ?", id)
	if ownerID != 0 {
		q = q.Where("user_id = ?", ownerID)
	}
	var n int64
	if err := q.Session(&gorm.Session{}).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return q.Where(map[string]any{"status": model.TicketStatusOpen}).
		Update("status", model.TicketStatusClosed).Error
}

// CloseAsStaffIf checks the live staff role in the close transaction.
func (s *Service) CloseAsStaffIf(ctx context.Context, id uint64, authorize func(*gorm.DB) error) error {
	return s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := authorize(tx); err != nil {
			return err
		}
		t, err := s.lock(tx, id)
		if err != nil {
			return wrap(err)
		}
		if t.Status == model.TicketStatusClosed {
			return nil
		}
		return tx.Model(t).Update("status", model.TicketStatusClosed).Error
	})
}

// CloseForOwner closes a ticket only while the authenticated account snapshot remains current.
func (s *Service) CloseForOwner(ctx context.Context, id uint64, session *model.User) error {
	return s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := LockOwner(tx, session); err != nil {
			return err
		}
		t, err := s.lock(tx, id)
		if err != nil {
			return wrap(err)
		}
		if t.UserID != session.ID {
			return ErrNotFound
		}
		if t.Status == model.TicketStatusClosed {
			return nil
		}
		return tx.Model(t).Update("status", model.TicketStatusClosed).Error
	})
}

// CountOpen returns the number of open tickets of userID.
func (s *Service) CountOpen(ctx context.Context, userID uint64) (int64, error) {
	var n int64
	err := s.a.DB.WithContext(ctx).Model(&model.Ticket{}).
		Where(map[string]any{"user_id": userID, "status": model.TicketStatusOpen}).Count(&n).Error
	return n, err
}

// Filter narrows List queries; nil / empty fields are ignored.
type Filter struct {
	UserID      *uint64
	Email       string // exact (normalized) owner e-mail
	Status      *model.TicketStatus
	ReplyStatus *model.TicketReplyStatus
}

// Query returns the tickets matching f (no order, no limit) for httpx.Paginate.
func (s *Service) Query(ctx context.Context, f Filter) *gorm.DB {
	return s.QueryWithDB(s.a.DB.WithContext(ctx), f)
}

// QueryWithDB builds a staff query in the caller's authorization transaction.
func (s *Service) QueryWithDB(db *gorm.DB, f Filter) *gorm.DB {
	q := db.Model(&model.Ticket{})
	if f.UserID != nil {
		q = q.Where("user_id = ?", *f.UserID)
	}
	if email := strings.ToLower(strings.TrimSpace(f.Email)); email != "" {
		q = q.Where("user_id IN (?)", db.Model(&model.User{}).Select("id").Where("email = ?", email))
	}
	if f.Status != nil {
		q = q.Where(map[string]any{"status": *f.Status})
	}
	if f.ReplyStatus != nil {
		q = q.Where(map[string]any{"reply_status": *f.ReplyStatus})
	}
	return q
}

// Owners returns id → e-mail for the owners of tickets (one query).
func (s *Service) Owners(ctx context.Context, tickets []model.Ticket) (map[uint64]string, error) {
	return s.OwnersWithDB(s.a.DB.WithContext(ctx), tickets)
}

// OwnersWithDB reads owner emails in the caller's authorization transaction.
func (s *Service) OwnersWithDB(db *gorm.DB, tickets []model.Ticket) (map[uint64]string, error) {
	out := make(map[uint64]string, len(tickets))
	if len(tickets) == 0 {
		return out, nil
	}
	ids := make([]uint64, 0, len(tickets))
	seen := make(map[uint64]bool, len(tickets))
	for _, t := range tickets {
		if !seen[t.UserID] {
			seen[t.UserID] = true
			ids = append(ids, t.UserID)
		}
	}
	var rows []struct {
		ID    uint64
		Email string
	}
	if err := db.Model(&model.User{}).Select("id", "email").Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r.Email
	}
	return out, nil
}

// lock loads the ticket row FOR UPDATE (PostgreSQL/MySQL) inside tx.
func (s *Service) lock(tx *gorm.DB, id uint64) (*model.Ticket, error) {
	var t model.Ticket
	if err := tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Where("id = ?", id).First(&t).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

func addMessage(tx *gorm.DB, t *model.Ticket, userID uint64, message string, mailID *string, updates map[string]any) error {
	if err := tx.Create(&model.TicketMessage{TicketID: t.ID, UserID: userID, Message: message, MailID: mailID}).Error; err != nil {
		return err
	}
	return tx.Model(&model.Ticket{}).Where("id = ?", t.ID).Updates(updates).Error
}

func notifyKey(id uint64) string { return "ticket:notified:" + strconv.FormatUint(id, 10) }

// notify e-mails the owner about a staff reply unless one was sent for this ticket within NotifyThrottle.
func (s *Service) notify(ctx context.Context, t *model.Ticket, message string) {
	send := false
	s.a.KV.Update(notifyKey(t.ID), NotifyThrottle, true, func(_ any, ok bool) any {
		send = !ok
		return true
	})
	if !send {
		return
	}
	var owner model.User
	if err := s.a.DB.WithContext(ctx).Select("id", "email").Where("id = ?", t.UserID).First(&owner).Error; err != nil {
		s.a.Log.Warn("ticket: reply notification skipped", "ticket_id", t.ID, "err", err)
		return
	}
	url := ""
	if base := strings.TrimRight(s.a.Settings.String("app_url"), "/"); base != "" {
		url = fmt.Sprintf("%s/tickets/%d", base, t.ID)
	}
	replyTo := ReplyAddress(s.a, t.ID, t.UserID)
	msg, err := s.a.Mailer.Render(owner.Email, mail.TplTicketReply, mail.Data{
		"Subject":      t.Subject,
		"Message":      message,
		"URL":          url,
		"ReplyByEmail": replyTo != "",
	})
	if err == nil {
		msg.ReplyTo = replyTo
		err = s.a.Mailer.Enqueue(msg)
	}
	if err != nil {
		s.a.Log.Warn("ticket: reply notification not queued", "ticket_id", t.ID, "err", err)
	}
}

func staffNotifyKey(id uint64) string { return "ticket:staff-notified:" + strconv.FormatUint(id, 10) }

// notifyStaff alerts administrators to an owner's reply unless it did for this ticket within NotifyThrottle.
func (s *Service) notifyStaff(ctx context.Context, t *model.Ticket, message string) {
	send := false
	s.a.KV.Update(staffNotifyKey(t.ID), NotifyThrottle, true, func(_ any, ok bool) any {
		send = !ok
		return true
	})
	if !send {
		return
	}
	var owner model.User
	if err := s.a.DB.WithContext(ctx).Select("id", "email").Where("id = ?", t.UserID).First(&owner).Error; err != nil {
		s.a.Log.Warn("ticket: reply alert skipped", "ticket_id", t.ID, "err", err)
		return
	}
	notify.Emit(s.a, notify.TicketUserReply(s.a, notify.Ticket{
		ID: t.ID, UserID: t.UserID, Email: owner.Email, Subject: t.Subject, Level: int(t.Level), Message: message,
	}))
}

func wrap(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
