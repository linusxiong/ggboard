package ordersvc

import (
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/auth"
	"github.com/linusxiong/ggboard/internal/model"
)

func testActor(u *model.User) *auth.Claims {
	return &auth.Claims{UUID: u.UUID, Email: u.Email, Ver: u.PasswordVersion,
		RegisteredClaims: jwt.RegisteredClaims{Subject: strconv.FormatUint(u.ID, 10)}}
}

func TestCheckoutUsesEmailFromVerifiedAccountSnapshot(t *testing.T) {
	f := newFixture(t)
	u := f.user("buyer@example.com")
	plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
	p := f.payment(true)
	o, err := f.svc.Create(ctx, u.ID, CreateInput{PlanID: plan.ID, Period: model.PeriodMonthly})
	if err != nil {
		t.Fatal(err)
	}
	var changed atomic.Bool
	const hook = "test:replace_after_checkout"
	if err := f.a.DB.Callback().Query().After("gorm:query").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table != "plans" || !changed.CompareAndSwap(false, true) {
			return
		}
		if err := f.a.DB.Model(&model.User{}).Where("id = ?", u.ID).
			Updates(map[string]any{"uuid": "replacement-account-uuid", "email": "replacement@example.com"}).Error; err != nil {
			tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.a.DB.Callback().Query().Remove(hook) })
	if _, err := f.svc.Checkout(ctx, u.ID, o.TradeNo, CheckoutInput{PaymentID: &p.ID, Actor: testActor(u)}); err != nil {
		t.Fatal(err)
	}
	if !changed.Load() || fake.last().UserEmail != u.Email {
		t.Fatalf("checkout exposed replacement account email: changed=%t sent=%q", changed.Load(), fake.last().UserEmail)
	}
}

func TestOldAccountSnapshotCannotSpendBalanceOrAlterOrder(t *testing.T) {
	f := newFixture(t)
	u := f.user("buyer@example.com")
	plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
	p := f.payment(true)
	actor := testActor(u)
	f.setUser(u, map[string]any{"balance": 1000, "password_version": u.PasswordVersion + 1})
	if _, err := f.svc.Create(ctx, u.ID, CreateInput{PlanID: plan.ID, Period: model.PeriodMonthly, Actor: actor}); status(err) != 401 {
		t.Fatalf("stale create: %v", err)
	}
	var count int64
	if err := f.a.DB.Model(&model.Order{}).Where("user_id = ?", u.ID).Count(&count).Error; err != nil || count != 0 || f.reload(u).Balance != 1000 {
		t.Fatalf("stale create changed orders or balance: count=%d err=%v", count, err)
	}

	f.setUser(u, map[string]any{"balance": 500})
	current := f.reload(u)
	o, err := f.svc.Create(ctx, u.ID, CreateInput{PlanID: plan.ID, Period: model.PeriodMonthly})
	if err != nil {
		t.Fatal(err)
	}
	if o.TotalAmount != 500 || o.BalanceAmount != 500 {
		t.Fatalf("order quote: %+v", o)
	}
	actor = testActor(current)
	f.setUser(u, map[string]any{"uuid": "replacement-account-instance"})
	if _, err := f.svc.Checkout(ctx, u.ID, o.TradeNo, CheckoutInput{PaymentID: &p.ID, Actor: actor}); status(err) != 401 {
		t.Fatalf("stale checkout: %v", err)
	}
	if got := f.order(o.TradeNo); got.PaymentID != nil || got.Status != model.OrderStatusPending {
		t.Fatalf("stale checkout changed order: %+v", got)
	}
	if _, err := f.svc.CancelForUser(ctx, o.ID, actor); status(err) != 401 {
		t.Fatalf("stale cancel: %v", err)
	}
	if got := f.order(o.TradeNo); got.Status != model.OrderStatusPending || f.reload(u).Balance != 0 {
		t.Fatalf("stale cancel changed order or balance: %+v", got)
	}
}

func TestOldAccountSnapshotCannotFulfilPendingFreeOrder(t *testing.T) {
	f := newFixture(t)
	u := f.user("buyer@example.com")
	plan := f.plan("Free", map[string]int64{model.PeriodMonthly: 0})
	o := &model.Order{TradeNo: "20261028000000999999", UserID: u.ID, PlanID: plan.ID,
		Type: model.OrderTypeNew, Period: model.PeriodMonthly, Status: model.OrderStatusPending}
	if err := f.a.DB.Create(o).Error; err != nil {
		t.Fatal(err)
	}
	actor := testActor(u)
	f.setUser(u, map[string]any{"email": "new@example.com"})
	if _, err := f.svc.Checkout(ctx, u.ID, o.TradeNo, CheckoutInput{Actor: actor}); status(err) != 401 {
		t.Fatalf("stale free checkout: %v", err)
	}
	if f.order(o.TradeNo).Status != model.OrderStatusPending || f.reload(u).PlanID != nil {
		t.Fatal("stale checkout fulfilled free order")
	}
}

func TestOldAccountSnapshotCannotReadCouponEligibility(t *testing.T) {
	f := newFixture(t)
	u := f.user("buyer@example.com")
	plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
	coupon := &model.Coupon{Code: "SAVE", Name: "Private", Type: model.CouponTypeAmount, Value: 100,
		Show: true, StartedAt: f.now.Add(-time.Hour), EndedAt: f.now.Add(time.Hour)}
	if err := f.a.DB.Create(coupon).Error; err != nil {
		t.Fatal(err)
	}
	actor := testActor(u)
	f.setUser(u, map[string]any{"uuid": "replacement-account-uuid"})
	if _, err := f.svc.CheckCouponForUser(ctx, u.ID, coupon.Code, plan.ID, model.PeriodMonthly, actor); status(err) != 401 {
		t.Fatalf("stale coupon check: %v", err)
	}
}

// Security review 2026-10-29: a user's cancel used to flip any pending order to cancelled first and only then check the
// owner, relying on the rollback. It now matches only the actor's own orders: another user's order is never updated.
func TestCancelForUserNeverTouchesAnotherUsersOrder(t *testing.T) {
	f := newFixture(t)
	owner := f.user("owner@example.com")
	other := f.user("other@example.com")
	plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
	o, err := f.svc.Create(ctx, owner.ID, CreateInput{PlanID: plan.ID, Period: model.PeriodMonthly})
	if err != nil {
		t.Fatal(err)
	}
	var touched atomic.Int64
	const cb = "test:count_order_updates"
	if err := f.a.DB.Callback().Update().After("gorm:update").Register(cb, func(tx *gorm.DB) {
		if tx.Statement.Table == "orders" {
			touched.Add(tx.RowsAffected)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.a.DB.Callback().Update().Remove(cb) })

	if _, err := f.svc.CancelForUser(ctx, o.ID, testActor(other)); status(err) != 404 {
		t.Fatalf("foreign cancel: %v, want 404", err)
	}
	if n := touched.Load(); n != 0 {
		t.Fatalf("foreign cancel updated %d order rows before failing", n)
	}
	if got := f.order(o.TradeNo); got.Status != model.OrderStatusPending {
		t.Fatalf("foreign cancel changed the order: %+v", got)
	}
	if _, err := f.svc.CancelForUser(ctx, o.ID, testActor(owner)); err != nil {
		t.Fatalf("own cancel: %v", err)
	}
	if touched.Load() == 0 {
		t.Fatal("the update counter never saw the owner's cancel; the assertion above proves nothing")
	}
}

// staleSessions are the account changes that end an in-flight session (MISTAKES #243).
var staleSessions = []struct {
	name string
	cols func(u *model.User) map[string]any
}{
	{"password change", func(u *model.User) map[string]any { return map[string]any{"password_version": u.PasswordVersion + 1} }},
	{"email change", func(*model.User) map[string]any { return map[string]any{"email": "new@example.com"} }},
	{"ban", func(*model.User) map[string]any { return map[string]any{"banned": true} }},
	{"same-ID replacement", func(*model.User) map[string]any { return map[string]any{"uuid": "replacement-account-uuid"} }},
}

// Checkout used to answer {type:"paid"} for a paid order (and 409/400/404 for the other early returns) before it
// checked the account snapshot, so a stale session learned the replaced account's order state. Every answer now
// waits for the snapshot check, and a valid session still gets the same answers.
func TestStaleCheckoutLearnsNothingAboutTheOrder(t *testing.T) {
	for _, change := range staleSessions {
		t.Run(change.name, func(t *testing.T) {
			f := newFixture(t)
			u := f.user("buyer@example.com")
			plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
			p := f.payment(true)
			var orders []*model.Order
			order := func(st model.OrderStatus, created time.Time) string {
				o := &model.Order{TradeNo: "202612080000000000" + strconv.Itoa(10+len(orders)), UserID: u.ID, PlanID: plan.ID,
					Type: model.OrderTypeNew, Period: model.PeriodMonthly, Status: st, TotalAmount: 1000, CreatedAt: created}
				if err := f.a.DB.Create(o).Error; err != nil {
					t.Fatal(err)
				}
				orders = append(orders, o)
				return o.TradeNo
			}
			cases := []struct {
				name    string
				tradeNo string
				in      CheckoutInput
				valid   int // status for a valid session; 0 is {type:"paid"}
			}{
				{"completed", order(model.OrderStatusCompleted, f.now), CheckoutInput{}, 0},
				{"discounted", order(model.OrderStatusDiscounted, f.now), CheckoutInput{}, 0},
				{"processing", order(model.OrderStatusProcessing, f.now), CheckoutInput{}, 0},
				{"cancelled", order(model.OrderStatusCancelled, f.now), CheckoutInput{PaymentID: &p.ID}, 409},
				{"expired", order(model.OrderStatusPending, f.now.Add(-24*time.Hour)), CheckoutInput{PaymentID: &p.ID}, 409},
				{"no payment_id", order(model.OrderStatusPending, f.now), CheckoutInput{}, 400},
				{"unknown trade_no", "20261208000000000099", CheckoutInput{PaymentID: &p.ID}, 404},
			}
			actor := testActor(u)
			for _, c := range cases {
				c.in.Actor = actor
				if res, err := f.svc.Checkout(ctx, u.ID, c.tradeNo, c.in); status(err) != c.valid || (err == nil && res.Type != PayTypePaid) {
					t.Fatalf("valid session, %s: %+v %v, want %d", c.name, res, err, c.valid)
				}
			}
			f.setUser(u, change.cols(u))
			for _, c := range cases {
				c.in.Actor = actor
				if res, err := f.svc.Checkout(ctx, u.ID, c.tradeNo, c.in); status(err) != 401 {
					t.Errorf("stale session, %s: %+v %v, want 401", c.name, res, err)
				}
			}
			for _, o := range orders {
				if got := f.order(o.TradeNo); got.Status != o.Status || got.PaymentID != nil {
					t.Fatalf("checkout changed order %s: %+v", o.TradeNo, got)
				}
			}
		})
	}
}

// The snapshot can also change after checkout's verified read while the order moves on (paid by a callback,
// cancelled by an administrator): the final transaction rechecks it before answering "paid", "cancelled" or "no
// longer pending", for a free order (fulfilled in checkout) and a gateway order alike.
func TestCheckoutRechecksSnapshotWhenOrderMovesOn(t *testing.T) {
	for _, c := range []struct {
		name  string
		total int64
		to    model.OrderStatus
	}{
		{"free order paid", 0, model.OrderStatusCompleted},
		{"free order cancelled", 0, model.OrderStatusCancelled},
		{"gateway order paid", 1000, model.OrderStatusCompleted},
		{"gateway order cancelled", 1000, model.OrderStatusCancelled},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			u := f.user("buyer@example.com")
			plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: c.total})
			p := f.payment(true)
			o := &model.Order{TradeNo: "20261208000000000001", UserID: u.ID, PlanID: plan.ID, Type: model.OrderTypeNew,
				Period: model.PeriodMonthly, Status: model.OrderStatusPending, TotalAmount: c.total}
			if err := f.a.DB.Create(o).Error; err != nil {
				t.Fatal(err)
			}
			var moved atomic.Bool
			const hook = "test:order_moves_on_after_checkout_read"
			if err := f.a.DB.Callback().Query().After("gorm:query").Register(hook, func(tx *gorm.DB) {
				if tx.Statement.Table != "orders" || !moved.CompareAndSwap(false, true) {
					return
				}
				// Same connection as the read, which may run inside checkout's transaction.
				db := tx.Session(&gorm.Session{NewDB: true})
				if err := db.Model(&model.Order{}).Where("id = ?", o.ID).Update("status", c.to).Error; err != nil {
					tx.AddError(err)
					return
				}
				if err := db.Model(&model.User{}).Where("id = ?", u.ID).Update("uuid", "replacement-account-uuid").Error; err != nil {
					tx.AddError(err)
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = f.a.DB.Callback().Query().Remove(hook) })
			res, err := f.svc.Checkout(ctx, u.ID, o.TradeNo, CheckoutInput{PaymentID: &p.ID, Actor: testActor(u)})
			if !moved.Load() || status(err) != 401 {
				t.Fatalf("checkout after the order moved on: moved=%t %+v %v, want 401", moved.Load(), res, err)
			}
			if got := f.order(o.TradeNo); got.Status != c.to || got.PaymentID != nil || f.reload(u).PlanID != nil {
				t.Fatalf("stale checkout changed the order or account: %+v", got)
			}
		})
	}
}

// A user's cancel answered 404 (unknown or another user's order) and 409 (paid or cancelled) before it checked the
// account snapshot. A stale session now gets 401 before any answer and changes nothing; a valid one keeps the answers.
func TestStaleCancelLearnsNothingAboutTheOrder(t *testing.T) {
	for _, change := range staleSessions {
		t.Run(change.name, func(t *testing.T) {
			f := newFixture(t)
			u := f.user("buyer@example.com")
			other := f.user("other@example.com")
			plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
			var orders []*model.Order
			order := func(owner *model.User, st model.OrderStatus) uint64 {
				o := &model.Order{TradeNo: "202612080000000001" + strconv.Itoa(10+len(orders)), UserID: owner.ID, PlanID: plan.ID,
					Type: model.OrderTypeNew, Period: model.PeriodMonthly, Status: st, TotalAmount: 900, BalanceAmount: 100}
				if err := f.a.DB.Create(o).Error; err != nil {
					t.Fatal(err)
				}
				orders = append(orders, o)
				return o.ID
			}
			cases := []struct {
				name  string
				id    uint64
				valid int // status for a valid session; 0 skips the valid call (it would cancel the order)
			}{
				{"completed", order(u, model.OrderStatusCompleted), 409},
				{"cancelled", order(u, model.OrderStatusCancelled), 409},
				{"another user's", order(other, model.OrderStatusPending), 404},
				{"unknown", 999999, 404},
				{"pending", order(u, model.OrderStatusPending), 0},
			}
			actor := testActor(u)
			for _, c := range cases {
				if c.valid == 0 {
					continue
				}
				if _, err := f.svc.CancelForUser(ctx, c.id, actor); status(err) != c.valid {
					t.Fatalf("valid session, %s: %v, want %d", c.name, err, c.valid)
				}
			}
			f.setUser(u, change.cols(u))
			for _, c := range cases {
				if o, err := f.svc.CancelForUser(ctx, c.id, actor); status(err) != 401 || o != nil {
					t.Errorf("stale session, %s: %+v %v, want 401", c.name, o, err)
				}
			}
			for _, o := range orders {
				if got := f.order(o.TradeNo); got.Status != o.Status {
					t.Fatalf("cancel changed order %s: %+v", o.TradeNo, got)
				}
			}
			if f.reload(u).Balance != 0 || f.reload(other).Balance != 0 {
				t.Fatal("cancel refunded a balance")
			}
		})
	}
}
