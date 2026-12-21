// Package user contains user-domain logic shared by the API packages: lookup, creation, authentication
// (with transparent hash upgrades), security resets, subscription URLs, traffic reset dates and the
// available-user lists delivered to nodes.
package user

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/auth"
	"github.com/linusxiong/ggboard/internal/cache"
	"github.com/linusxiong/ggboard/internal/model"
)

// Errors.
var (
	ErrInvalidCredentials = errors.New("user: invalid email or password")
	ErrBanned             = errors.New("user: account is banned")
	ErrEmailTaken         = errors.New("user: email already registered")
	ErrNotFound           = errors.New("user: not found")
)

// SubscribePath is the client subscription endpoint (token appended).
const SubscribePath = "/api/v1/client/subscribe?token="

// NodeUsersNamespace is the cache namespace of AvailableUsersForGroups (see InvalidateNodeUsers).
const NodeUsersNamespace = "node_users"

// NodeUsersTTL is how long available-user lists are cached.
const NodeUsersTTL = 60 * time.Second

// Service is cheap to construct: user.New(a) per request is fine.
type Service struct{ a *app.App }

// New returns a Service bound to a.
func New(a *app.App) *Service { return &Service{a: a} }

// NormalizeEmail lower-cases and trims an email address.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// NewToken returns a 32-char random hex subscription token.
func NewToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("user: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b[:])
}

// FindByID loads a user (ErrNotFound when missing).
func (s *Service) FindByID(ctx context.Context, id uint64) (*model.User, error) {
	return s.first(ctx, "id = ?", id)
}

// FindByEmail loads a user by (normalized) email. The stored value must match byte for byte: MySQL tables use
// utf8mb4_unicode_ci, where 'bób@gmáil.com' = 'bob@gmail.com', which would let a look-alike address (whose
// owner receives the reset code) resolve to someone else's account.
func (s *Service) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	email = NormalizeEmail(email)
	u, err := s.first(ctx, "email = ?", email)
	if err == nil && u.Email != email {
		return nil, ErrNotFound
	}
	return u, err
}

// FindByToken loads a user by subscription token (exact match, also on MySQL's case-insensitive collation).
func (s *Service) FindByToken(ctx context.Context, token string) (*model.User, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	u, err := s.first(ctx, "token = ?", token)
	if err == nil && u.Token != token {
		return nil, ErrNotFound
	}
	return u, err
}

// SubscriberColumns are the columns of the users SubscriberByToken and SubscriberByID return: all that a subscription
// request reads (its checks, the engine and the formats). Reading a third of the row halves the cost of the two
// lookups every request makes. TestSubscriberColumns (internal/api/client) fails when a format reads another one.
var SubscriberColumns = []string{"id", "email", "uuid", "token", "password_version", "banned", "plan_id", "group_id",
	"u", "d", "transfer_enable", "expired_at", "next_reset_at"}

// SubscriberByToken is FindByToken with SubscriberColumns only. Never save the returned user.
func (s *Service) SubscriberByToken(ctx context.Context, token string) (*model.User, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	u, err := s.subscriber(ctx, "token = ?", token)
	if err == nil && u.Token != token { // MySQL compares case-insensitively
		return nil, ErrNotFound
	}
	return u, err
}

// SubscriberByID is FindByID with SubscriberColumns only. Never save the returned user.
func (s *Service) SubscriberByID(ctx context.Context, id uint64) (*model.User, error) {
	return s.subscriber(ctx, "id = ?", id)
}

func (s *Service) subscriber(ctx context.Context, query string, arg any) (*model.User, error) {
	var u model.User
	err := s.a.DB.WithContext(ctx).Select(SubscriberColumns).Where(query, arg).Take(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Service) first(ctx context.Context, query string, arg any) (*model.User, error) {
	var u model.User
	err := s.a.DB.WithContext(ctx).Where(query, arg).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// CreateOptions are optional attributes of a new user.
type CreateOptions struct {
	PlanID         *uint64
	GroupID        *uint64
	TransferEnable int64 // bytes
	ExpiredAt      *time.Time
	SpeedLimit     *int
	DeviceLimit    *int
	ConnLimit      *int
	InviteUserID   *uint64
	Balance        int64
	IsAdmin        bool
	IsStaff        bool
	Remarks        string
	// PasswordHash, when set, is stored as-is instead of hashing the password (imports).
	PasswordHash string
}

// Create registers a user with a hashed password, fresh uuid/token and remind defaults from settings.
// It returns ErrEmailTaken for duplicates.
func (s *Service) Create(ctx context.Context, email, password string, opts CreateOptions) (*model.User, error) {
	u, err := s.CreateWithDB(s.a.DB.WithContext(ctx), email, password, opts)
	if err == nil {
		s.InvalidateNodeUsers()
	}
	return u, err
}

// CreateWithDB inserts a user in the caller's transaction without invalidating caches before commit.
func (s *Service) CreateWithDB(db *gorm.DB, email, password string, opts CreateOptions) (*model.User, error) {
	email = NormalizeEmail(email)
	if email == "" {
		return nil, errors.New("user: email is required")
	}
	hash := opts.PasswordHash
	if hash == "" {
		var err error
		if hash, err = auth.HashPassword(password); err != nil {
			return nil, err
		}
	}
	u := &model.User{
		Email:          email,
		PasswordHash:   hash,
		UUID:           uuid.NewString(),
		Token:          NewToken(),
		PlanID:         opts.PlanID,
		GroupID:        opts.GroupID,
		TransferEnable: opts.TransferEnable,
		ExpiredAt:      opts.ExpiredAt,
		SpeedLimit:     opts.SpeedLimit,
		DeviceLimit:    opts.DeviceLimit,
		ConnLimit:      opts.ConnLimit,
		InviteUserID:   opts.InviteUserID,
		Balance:        opts.Balance,
		IsAdmin:        opts.IsAdmin,
		IsStaff:        opts.IsStaff,
		Remarks:        opts.Remarks,
		RemindExpire:   s.a.Settings.Bool("default_remind_expire"),
		RemindTraffic:  s.a.Settings.Bool("default_remind_traffic"),
	}
	err := db.Create(u).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, ErrEmailTaken
	}
	if err != nil {
		return nil, fmt.Errorf("user: create: %w", err)
	}
	return u, nil
}

// SetPassword stores a new argon2id hash and bumps password_version (invalidating existing sessions).
func (s *Service) SetPassword(ctx context.Context, u *model.User, password string) error {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	res := s.a.DB.WithContext(ctx).Model(&model.User{}).
		Where("id = ? AND email = ? AND uuid = ? AND password_hash = ? AND password_version = ? AND banned = ?",
			u.ID, u.Email, u.UUID, u.PasswordHash, u.PasswordVersion, u.Banned).
		Updates(map[string]any{
			"password_hash":    hash,
			"password_version": gorm.Expr("password_version + 1"),
		})
	if res.Error != nil {
		return fmt.Errorf("user: set password: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	u.PasswordHash = hash
	u.PasswordVersion++
	auth.InvalidateUser(s.a, u.ID)
	return nil
}

// Authenticate verifies email/password. Legacy hashes (bcrypt, Xboard) are upgraded to argon2id without
// bumping password_version. Banned users get ErrBanned (after a correct password).
func (s *Service) Authenticate(ctx context.Context, email, password string) (*model.User, error) {
	u, err := s.FindByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		auth.VerifyDummy(password) // same timing as a wrong password: no account-existence oracle
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if !auth.VerifyPassword(u.PasswordHash, password) {
		return nil, ErrInvalidCredentials
	}
	if auth.NeedsRehash(u.PasswordHash) {
		if hash, herr := auth.HashPassword(password); herr == nil {
			// Conditional on the hash just verified: a password change or reset committed meanwhile must not be
			// overwritten with the hash of the old password.
			res := s.a.DB.WithContext(ctx).Model(&model.User{}).Where("id = ? AND password_hash = ?", u.ID, u.PasswordHash).
				UpdateColumn("password_hash", hash)
			if res.Error != nil {
				s.a.Log.Warn("user: password rehash failed", "user_id", u.ID, "err", res.Error)
			} else if res.RowsAffected == 1 {
				u.PasswordHash = hash
			}
		}
	}
	if u.Banned {
		return u, ErrBanned
	}
	return u, nil
}

// RecordLogin stores last_login_at / last_login_ip.
func (s *Service) RecordLogin(ctx context.Context, u *model.User, ip string) error {
	now := time.Now()
	if len(ip) > 45 {
		ip = ip[:45]
	}
	if err := s.a.DB.WithContext(ctx).Model(&model.User{}).Where("id = ?", u.ID).
		UpdateColumns(map[string]any{"last_login_at": now, "last_login_ip": ip}).Error; err != nil {
		return err
	}
	u.LastLoginAt, u.LastLoginIP = &now, ip
	return nil
}

// ResetSecurity issues a new uuid and subscription token and bumps password_version.
func (s *Service) ResetSecurity(ctx context.Context, u *model.User) error {
	if err := s.ResetSecurityWithDB(s.a.DB.WithContext(ctx), u); err != nil {
		return err
	}
	auth.InvalidateUser(s.a, u.ID)
	s.InvalidateNodeUsers()
	return nil
}

// ResetSecurityWithDB rotates credentials in the caller's transaction without invalidating caches before commit.
func (s *Service) ResetSecurityWithDB(db *gorm.DB, u *model.User) error {
	newUUID, newToken := uuid.NewString(), NewToken()
	res := db.Model(&model.User{}).
		Where("id = ? AND email = ? AND uuid = ? AND password_version = ? AND banned = ?",
			u.ID, u.Email, u.UUID, u.PasswordVersion, u.Banned).
		Updates(map[string]any{
			"uuid":             newUUID,
			"token":            newToken,
			"password_version": gorm.Expr("password_version + 1"),
		})
	if res.Error != nil {
		return fmt.Errorf("user: reset security: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	u.UUID, u.Token = newUUID, newToken
	u.PasswordVersion++
	return nil
}

// RotateToken issues a new subscription token only: the uuid (node credentials) and password_version
// (sessions) are kept, so clients just need the new link. The old token stops working at once.
func (s *Service) RotateToken(ctx context.Context, u *model.User) error {
	newToken := NewToken()
	res := s.a.DB.WithContext(ctx).Model(&model.User{}).
		Where("id = ? AND email = ? AND uuid = ? AND password_version = ? AND banned = ?",
			u.ID, u.Email, u.UUID, u.PasswordVersion, u.Banned).
		Update("token", newToken)
	if res.Error != nil {
		return fmt.Errorf("user: rotate token: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	u.Token = newToken
	auth.InvalidateUser(s.a, u.ID)
	return nil
}

// SubscribeURL returns the subscription URL: a random entry of settings.subscribe_url, else app_url, plus
// SubscribePath + token. Without any configured base it returns the path only.
func (s *Service) SubscribeURL(u *model.User) string {
	bases := s.a.Settings.Strings("subscribe_url")
	base := ""
	if len(bases) > 0 {
		base = bases[mrand.IntN(len(bases))] //nolint:gosec // load spreading, not security sensitive
	} else {
		base = s.a.Settings.String("app_url")
	}
	return strings.TrimRight(base, "/") + SubscribePath + url.QueryEscape(u.Token)
}

// ResetMethodFor returns the effective reset method of plan (nil plan method -> settings.reset_traffic_method).
func (s *Service) ResetMethodFor(plan *model.Plan) model.ResetMethod {
	if plan != nil && plan.ResetTrafficMethod != nil {
		return *plan.ResetTrafficMethod
	}
	return model.ResetMethod(s.a.Settings.Int("reset_traffic_method"))
}

// ComputeNextResetAt returns when u's traffic resets next under plan, or nil (no plan, no expiry, or
// method "never"). See NextResetAt.
func (s *Service) ComputeNextResetAt(u *model.User, plan *model.Plan, now time.Time) *time.Time {
	if plan == nil {
		return nil
	}
	return NextResetAt(s.ResetMethodFor(plan), u.ExpiredAt, now)
}

// ResetDay returns the whole days until u.next_reset_at (rounded up, minimum 0), or nil if none.
func (s *Service) ResetDay(u *model.User) *int {
	return ResetDays(u.NextResetAt, time.Now())
}

// ResetDays returns ceil((next - now) / 24h) (minimum 0), or nil when next is nil.
func ResetDays(next *time.Time, now time.Time) *int {
	if next == nil {
		return nil
	}
	d := next.Sub(now)
	days := 0
	if d > 0 {
		days = int((d + 24*time.Hour - 1) / (24 * time.Hour))
	}
	return &days
}

// NodeUser is the per-user record delivered to node backends (0 = unlimited). Its JSON is the UniProxy /user element;
// ConnLimit is only sent to soga (tcp_limit, docs/NODE_PROTOCOLS.md §3.2), since XrayR and V2bX read no such field.
type NodeUser struct {
	ID          uint64 `json:"id"`
	UUID        string `json:"uuid"`
	SpeedLimit  int    `json:"speed_limit"`
	DeviceLimit int    `json:"device_limit"`
	ConnLimit   int    `json:"-"`
}

// AvailableUsersForGroups returns available users (not banned, not expired, u+d < transfer_enable) whose
// group_id is in groupIDs, ordered by id. Results are cached for 60s per group set and shared between
// callers: do not mutate the returned slice.
func (s *Service) AvailableUsersForGroups(ctx context.Context, groupIDs []uint64) ([]NodeUser, error) {
	ids := slices.Clone(groupIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if len(ids) == 0 {
		return []NodeUser{}, nil
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatUint(id, 10)
	}
	key := s.a.Cache.Key(NodeUsersNamespace, strings.Join(parts, ","))
	lctx := context.WithoutCancel(ctx) // singleflight: the load is shared by concurrent callers, so it must not fail because the first caller went away
	return cache.GetOrLoad(s.a.Cache, key, NodeUsersTTL, func() ([]NodeUser, error) {
		out := []NodeUser{}
		err := s.a.DB.WithContext(lctx).Model(&model.User{}).
			Select("id", "uuid", "speed_limit", "device_limit", "conn_limit"). // NULL limits read as 0
			Where("group_id IN ?", ids).
			Where("banned = ?", false).
			Where("expired_at IS NULL OR expired_at > ?", time.Now()).
			Where("u >= 0 AND d >= 0 AND u < transfer_enable AND d < transfer_enable - u").
			Order("id").
			Find(&out).Error
		if err != nil {
			return nil, err
		}
		return out, nil
	})
}

// InvalidateNodeUsers drops every cached AvailableUsersForGroups result (call after changing users' plan,
// group, ban, traffic or expiry when nodes must see it before the 60s TTL).
func (s *Service) InvalidateNodeUsers() { s.a.Cache.InvalidateNamespace(NodeUsersNamespace) }

// MarkEmailVerified stamps u's email_verified_at with the current time unless it is already set. Call it once
// whoever controls the account has proved control of its mailbox (an email code at registration) or the address
// comes from an administrator (admin-created accounts).
func (s *Service) MarkEmailVerified(ctx context.Context, u *model.User) error {
	now := time.Now()
	res := s.a.DB.WithContext(ctx).Model(&model.User{}).Where("id = ? AND email_verified_at IS NULL", u.ID).
		UpdateColumn("email_verified_at", now)
	if res.Error != nil {
		return fmt.Errorf("user: mark email verified: %w", res.Error)
	}
	if res.RowsAffected == 1 {
		u.EmailVerifiedAt = &now
	}
	return nil
}

// mfaConfiguredCacheKey is the cache namespace of internal/service/mfa Configured ("mfa:configured:<id>", see
// cacheStatusKeyNS there; that package imports this one, so the namespace is spelled out here).
func mfaConfiguredCacheKey(id uint64) string { return "mfa:configured:" + strconv.FormatUint(id, 10) }

// SubscriptionKeyCacheNamespace is the per-user cache namespace of the hosted age key
// (internal/subscription/guard LoadKey). That package imports this one so the two cannot drift.
func SubscriptionKeyCacheNamespace(id uint64) string {
	return "subscription_key:" + strconv.FormatUint(id, 10)
}

// Reclaimed describes what ReclaimAccount removed.
type Reclaimed struct {
	Passkeys int64 // passkeys deleted
	MFA      bool  // a user_mfa row (TOTP, backup codes, WebAuthn user handle) was deleted
	Telegram bool  // a Telegram binding was cleared
	AgeKey   bool  // the hosted age key pair (model.SubscriptionKey, whose private key the holder saw) was deleted
}

// errVerified rolls back ReclaimAccount when the account turned out to be verified (or gone).
var errVerified = errors.New("user: email already verified")

// ReclaimAccount handles the first proof of mailbox ownership on an account whose email was never verified
// (email_verified_at IS NULL: with email_verify off anyone can register someone else's address). The mailbox
// owner takes the account over, so nothing the previous holder set up may survive. In one transaction it stores
// the new password, issues a new uuid (node credential) and subscription token, bumps password_version once
// (every session ends), clears the Telegram binding, deletes every passkey and the user_mfa row (TOTP, backup
// codes, WebAuthn user handle) and the hosted age key pair (the previous holder saw its private key, and a
// subscription encrypted to it would be unreadable for the owner), and stamps email_verified_at. It returns nil (and changes nothing) when the
// account is already verified or no longer exists: the caller then uses SetPassword. A Telegram bind code the
// previous holder requested is revoked by the caller (internal/notify/telegram Unbind).
func (s *Service) ReclaimAccount(ctx context.Context, u *model.User, password string) (*Reclaimed, error) {
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	now, newUUID, newToken := time.Now(), uuid.NewString(), NewToken()
	out := Reclaimed{Telegram: u.TelegramID != nil}
	err = s.a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.User{}).
			Where("id = ? AND email = ? AND uuid = ? AND password_hash = ? AND password_version = ? AND email_verified_at IS NULL",
				u.ID, u.Email, u.UUID, u.PasswordHash, u.PasswordVersion).
			Updates(map[string]any{
				"password_hash":     hash,
				"password_version":  gorm.Expr("password_version + 1"),
				"uuid":              newUUID,
				"token":             newToken,
				"telegram_id":       nil,
				"telegram_username": nil,
				"email_verified_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errVerified
		}
		pk := tx.Where("user_id = ?", u.ID).Delete(&model.Passkey{})
		if pk.Error != nil {
			return pk.Error
		}
		mfa := tx.Where("user_id = ?", u.ID).Delete(&model.UserMFA{})
		if mfa.Error != nil {
			return mfa.Error
		}
		ak := tx.Where("user_id = ?", u.ID).Delete(&model.SubscriptionKey{})
		if ak.Error != nil {
			return ak.Error
		}
		out.Passkeys, out.MFA, out.AgeKey = pk.RowsAffected, mfa.RowsAffected > 0, ak.RowsAffected > 0
		return nil
	})
	if errors.Is(err, errVerified) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("user: reclaim account: %w", err)
	}
	u.PasswordHash, u.UUID, u.Token = hash, newUUID, newToken
	u.PasswordVersion++
	u.TelegramID, u.TelegramUsername, u.EmailVerifiedAt = nil, nil, &now
	auth.InvalidateUser(s.a, u.ID)
	s.a.Cache.InvalidateNamespace(mfaConfiguredCacheKey(u.ID))
	s.a.Cache.InvalidateNamespace(SubscriptionKeyCacheNamespace(u.ID))
	s.InvalidateNodeUsers()
	return &out, nil
}
