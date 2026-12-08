package ordersvc

import (
	"strconv"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/model"
)

// An administrator demoted or banned while a request is in flight gets 403 from every order action (docs/API.md
// §Admin orders), a changed account binding 401; nothing is changed either way.
func TestDemotedAdminCannotChangeOrders(t *testing.T) {
	for _, tc := range []struct {
		name    string
		change  map[string]any
		restore map[string]any
		want    int
	}{
		{"demoted", map[string]any{"is_admin": false}, map[string]any{"is_admin": true}, 403},
		{"banned", map[string]any{"banned": true}, map[string]any{"banned": false}, 403},
		{"password", map[string]any{"password_version": 7}, map[string]any{"password_version": 0}, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			admin := f.user("admin@example.com")
			f.setUser(admin, map[string]any{"is_admin": true})
			actor := testActor(f.reload(admin))
			u := f.user("buyer@example.com")
			plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
			o, err := f.svc.Create(ctx, u.ID, CreateInput{PlanID: plan.ID, Period: model.PeriodMonthly})
			if err != nil {
				t.Fatal(err)
			}
			f.setUser(admin, tc.change)
			if _, err := f.svc.MarkPaidAs(ctx, o.ID, actor); status(err) != tc.want {
				t.Fatalf("marked order paid: %v", err)
			}
			if _, err := f.svc.CancelForAdmin(ctx, o.ID, actor); status(err) != tc.want {
				t.Fatalf("cancelled order: %v", err)
			}
			if _, err := f.svc.SetCommissionStatusAs(ctx, o.ID, model.CommissionStatusProcessing, actor); status(err) != tc.want {
				t.Fatalf("approved commission: %v", err)
			}
			other := f.user("other@example.com")
			if _, err := f.svc.Assign(ctx, AssignInput{UserID: other.ID, PlanID: plan.ID, Period: model.PeriodMonthly, Admin: actor}); status(err) != tc.want {
				t.Fatalf("assigned order: %v", err)
			}
			if got := f.order(o.TradeNo); got.Status != model.OrderStatusPending || got.CommissionStatus != model.CommissionStatusPending || f.reload(u).PlanID != nil {
				t.Fatalf("changed order or entitlement: %+v", got)
			}
			var count int64
			if err := f.a.DB.Model(&model.Order{}).Where("user_id = ?", other.ID).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("assigned an order: count=%d err=%v", count, err)
			}
			f.setUser(admin, tc.restore)
			if paid, err := f.svc.MarkPaidAs(ctx, o.ID, actor); err != nil || paid == nil || paid.Status != model.OrderStatusCompleted {
				t.Fatalf("restored admin could not mark paid: order=%+v err=%v", paid, err)
			}
		})
	}
}

// MarkPaidAs and CancelForAdmin answered 404 (unknown order) and 409 (not pending) before the live admin check, so a
// demoted or banned administrator still learned which orders exist and their state (MISTAKES #260). Every order
// action now answers 403 (demoted, banned) or 401 (changed binding) first, with no order and no change.
func TestDemotedAdminLearnsNothingAboutOrders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change map[string]any
		want   int
	}{
		{"demoted", map[string]any{"is_admin": false}, 403},
		{"banned", map[string]any{"banned": true}, 403},
		{"password", map[string]any{"password_version": 7}, 401},
		{"same-ID replacement", map[string]any{"uuid": "replacement-admin-uuid"}, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			admin := f.user("admin@example.com")
			f.setUser(admin, map[string]any{"is_admin": true})
			actor := testActor(f.reload(admin))
			u := f.user("buyer@example.com")
			plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
			var orders []*model.Order
			order := func(st model.OrderStatus, cs model.CommissionStatus) uint64 {
				o := &model.Order{TradeNo: "202612080000000002" + strconv.Itoa(10+len(orders)), UserID: u.ID, PlanID: plan.ID,
					Type: model.OrderTypeNew, Period: model.PeriodMonthly, Status: st, CommissionStatus: cs, TotalAmount: 1000}
				if err := f.a.DB.Create(o).Error; err != nil {
					t.Fatal(err)
				}
				orders = append(orders, o)
				return o.ID
			}
			completed := order(model.OrderStatusCompleted, model.CommissionStatusPending)
			cancelled := order(model.OrderStatusCancelled, model.CommissionStatusPending)
			paidOut := order(model.OrderStatusCompleted, model.CommissionStatusValid)
			const unknown = 999999
			markPaid := func(id uint64) func() (*model.Order, error) {
				return func() (*model.Order, error) { return f.svc.MarkPaidAs(ctx, id, actor) }
			}
			cancel := func(id uint64) func() (*model.Order, error) {
				return func() (*model.Order, error) { return f.svc.CancelForAdmin(ctx, id, actor) }
			}
			commission := func(id uint64) func() (*model.Order, error) {
				return func() (*model.Order, error) {
					return f.svc.SetCommissionStatusAs(ctx, id, model.CommissionStatusProcessing, actor)
				}
			}
			calls := []struct {
				name  string
				run   func() (*model.Order, error)
				valid int // status for a live administrator
			}{
				{"mark paid: completed", markPaid(completed), 409},
				{"mark paid: cancelled", markPaid(cancelled), 409},
				{"mark paid: unknown", markPaid(unknown), 404},
				{"cancel: completed", cancel(completed), 409},
				{"cancel: cancelled", cancel(cancelled), 409},
				{"cancel: unknown", cancel(unknown), 404},
				{"commission: paid out", commission(paidOut), 409},
				{"commission: unknown", commission(unknown), 404},
			}
			for _, c := range calls {
				if _, err := c.run(); status(err) != c.valid {
					t.Fatalf("live admin, %s: %v, want %d", c.name, err, c.valid)
				}
			}
			f.setUser(admin, tc.change)
			for _, c := range calls {
				if o, err := c.run(); status(err) != tc.want || o != nil {
					t.Errorf("%s: %+v %v, want %d", c.name, o, err, tc.want)
				}
			}
			for _, o := range orders {
				if got := f.order(o.TradeNo); got.Status != o.Status || got.CommissionStatus != o.CommissionStatus {
					t.Fatalf("changed order %s: %+v", o.TradeNo, got)
				}
			}
		})
	}
}

// The administrator can also be demoted after mark-paid's checked read while the order moves on (paid by a
// callback): the claiming transaction rechecks the administrator before answering "not pending".
func TestMarkPaidRechecksAdminWhenOrderMovesOn(t *testing.T) {
	f := newFixture(t)
	admin := f.user("admin@example.com")
	f.setUser(admin, map[string]any{"is_admin": true})
	actor := testActor(f.reload(admin))
	u := f.user("buyer@example.com")
	plan := f.plan("Pro", map[string]int64{model.PeriodMonthly: 1000})
	o := &model.Order{TradeNo: "20261208000000000301", UserID: u.ID, PlanID: plan.ID, Type: model.OrderTypeNew,
		Period: model.PeriodMonthly, Status: model.OrderStatusPending, TotalAmount: 1000}
	if err := f.a.DB.Create(o).Error; err != nil {
		t.Fatal(err)
	}
	var moved atomic.Bool
	const hook = "test:order_paid_and_admin_demoted_after_read"
	if err := f.a.DB.Callback().Query().After("gorm:query").Register(hook, func(tx *gorm.DB) {
		if tx.Statement.Table != "orders" || !moved.CompareAndSwap(false, true) {
			return
		}
		// Same connection as the read, which may run inside mark-paid's transaction.
		db := tx.Session(&gorm.Session{NewDB: true})
		if err := db.Model(&model.Order{}).Where("id = ?", o.ID).Update("status", model.OrderStatusCompleted).Error; err != nil {
			tx.AddError(err)
			return
		}
		if err := db.Model(&model.User{}).Where("id = ?", admin.ID).Update("is_admin", false).Error; err != nil {
			tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.a.DB.Callback().Query().Remove(hook) })
	if paid, err := f.svc.MarkPaidAs(ctx, o.ID, actor); !moved.Load() || status(err) != 403 || paid != nil {
		t.Fatalf("mark paid after the order moved on: moved=%t %+v %v, want 403", moved.Load(), paid, err)
	}
	if f.reload(u).PlanID != nil {
		t.Fatal("mark paid fulfilled the order")
	}
}
