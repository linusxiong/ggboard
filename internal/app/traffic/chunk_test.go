package traffic_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/app/traffic"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/testutil"
)

var errInjected = errors.New("injected")

// failStatements makes the writes of db for which fail returns true return an error: before they run, or after (the
// statement has taken effect in its transaction, which must then be rolled back).
func failStatements(t *testing.T, db *gorm.DB, before, after func() bool) {
	t.Helper()
	inject := func(fail func() bool) func(*gorm.DB) {
		return func(tx *gorm.DB) {
			if fail() {
				_ = tx.AddError(errInjected)
			}
		}
	}
	for _, err := range []error{
		db.Callback().Create().Before("gorm:create").Register("test:create_before", inject(before)),
		db.Callback().Create().After("gorm:create").Register("test:create_after", inject(after)),
		db.Callback().Raw().Before("gorm:raw").Register("test:raw_before", inject(before)),
		db.Callback().Raw().After("gorm:raw").Register("test:raw_after", inject(after)),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

type key struct{ user, node uint64 }

// checkTotals compares the three tables with the raw traffic reported (every rate is 2).
func checkTotals(t *testing.T, db *gorm.DB, users []model.User, want map[key]traffic.Usage) {
	t.Helper()
	perUser, perNode := map[uint64]traffic.Usage{}, map[uint64]traffic.Usage{}
	for k, v := range want {
		u, n := perUser[k.user], perNode[k.node]
		perUser[k.user] = traffic.Usage{Up: u.Up + 2*v.Up, Down: u.Down + 2*v.Down}
		perNode[k.node] = traffic.Usage{Up: n.Up + v.Up, Down: n.Down + v.Down}
	}
	var rows []model.User
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for i, r := range rows { // users holds the counters before the traffic
		if got := (traffic.Usage{Up: r.U - users[i].U, Down: r.D - users[i].D}); r.ID != users[i].ID || got != perUser[r.ID] {
			t.Errorf("user %d: %+v, want %+v", r.ID, got, perUser[r.ID])
		}
	}
	var su []model.StatUser
	if err := db.Find(&su).Error; err != nil {
		t.Fatal(err)
	}
	if len(su) != len(want) {
		t.Errorf("stat_users has %d rows, want %d", len(su), len(want))
	}
	for _, r := range su {
		w := want[key{r.UserID, r.NodeID}]
		if r.U != 2*w.Up || r.D != 2*w.Down {
			t.Errorf("stat_users %d/%d: %d/%d, want 2×%+v", r.UserID, r.NodeID, r.U, r.D, w)
		}
	}
	var sn []model.StatNode
	if err := db.Find(&sn).Error; err != nil {
		t.Fatal(err)
	}
	if len(sn) != len(perNode) {
		t.Errorf("stat_nodes has %d rows, want %d", len(sn), len(perNode))
	}
	for _, r := range sn {
		if got := (traffic.Usage{Up: r.U, Down: r.D}); got != perNode[r.NodeID] {
			t.Errorf("node %d: %+v, want %+v", r.NodeID, got, perNode[r.NodeID])
		}
	}
}

// A window is written in several transactions. Whichever statement of the flush fails, the traffic committed before
// it is not written again and everything else is kept for the next flush.
func TestFlushFailsAtEveryStatement(t *testing.T) {
	const users, nodes = 7, 3
	for _, when := range []string{"before", "after"} {
		for failAt := 1; ; failAt++ {
			a := testutil.NewTestApp(t)
			us := testutil.SeedUsers(t, a, users, 1, "chunk-")
			calls, armed := 0, true
			fail := func(w string) func() bool {
				return func() bool {
					if w != when || !armed {
						return false
					}
					calls++
					return calls == failAt
				}
			}
			failStatements(t, a.DB, fail("before"), fail("after"))

			acc := traffic.New()
			acc.SetChunk(5) // two users of three nodes: the chunk ends at a user, not at five pairs
			want := map[key]traffic.Usage{}
			for i := range us {
				for n := range uint64(nodes) {
					v := traffic.Usage{Up: int64(i) + 1, Down: int64(n) + 10}
					acc.Add(n+1, us[i].ID, 2, v.Up, v.Down)
					want[key{us[i].ID, n + 1}] = v
				}
			}
			err := acc.Flush(t.Context(), a.DB)
			if err == nil {
				if failAt <= 4*3 { // four chunks of an UPDATE and two upserts
					t.Fatalf("the flush ran only %d statements", failAt-1)
				}
				checkTotals(t, a.DB, us, want)
				break
			}
			if !errors.Is(err, errInjected) {
				t.Fatal(err)
			}
			committed := (failAt - 1) / 3 * 2 * nodes // whole chunks before the failing one
			if got := acc.Pending(); got != users*nodes-committed {
				t.Fatalf("%s statement %d: %d pairs pending, want %d", when, failAt, got, users*nodes-committed)
			}
			armed = false
			if err := acc.Flush(t.Context(), a.DB); err != nil {
				t.Fatal(err)
			}
			checkTotals(t, a.DB, us, want)
			if t.Failed() {
				t.Fatalf("after a failure %s statement %d", when, failAt)
			}
		}
	}
}

// Reports arrive while windows are flushed and some flushes fail: the totals stay exact.
func TestConcurrentReportsAndFailingFlushes(t *testing.T) {
	const users, nodes, reports = 40, 6, 60
	a := testutil.NewTestApp(t)
	us := testutil.SeedUsers(t, a, users, 1, "conc-")
	var (
		mu    sync.Mutex
		rng   = rand.New(rand.NewPCG(1, 2))
		armed = true
	)
	fail := func() bool {
		mu.Lock()
		defer mu.Unlock()
		return armed && rng.IntN(12) == 0
	}
	failStatements(t, a.DB, fail, fail)
	acc := traffic.New()
	acc.SetChunk(16)

	want := map[key]traffic.Usage{}
	var wantMu sync.Mutex
	var wg sync.WaitGroup
	for n := range uint64(nodes) {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(n, 7))
			for range reports {
				report := map[uint64]traffic.Usage{}
				for range 10 {
					report[us[r.IntN(users)].ID] = traffic.Usage{Up: r.Int64N(1000) + 1, Down: r.Int64N(1000)}
				}
				acc.AddReport(n+1, 2, report)
				wantMu.Lock()
				for id, v := range report {
					w := want[key{id, n + 1}]
					want[key{id, n + 1}] = traffic.Usage{Up: w.Up + v.Up, Down: w.Down + v.Down}
				}
				wantMu.Unlock()
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	failed := 0
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		if acc.Flush(context.Background(), a.DB) != nil {
			failed++
		}
	}
	mu.Lock()
	armed = false
	mu.Unlock()
	if err := acc.Flush(context.Background(), a.DB); err != nil {
		t.Fatal(err)
	}
	if acc.Pending() != 0 {
		t.Fatalf("%d pairs still pending", acc.Pending())
	}
	if failed == 0 {
		t.Fatal("no flush failed")
	}
	checkTotals(t, a.DB, us, want)
}

// Traffic of deleted users is dropped without failing the chunk, also next to known users in one statement.
func TestFlushSkipsUnknownUsersInEveryChunk(t *testing.T) {
	a := testutil.NewTestApp(t)
	us := testutil.SeedUsers(t, a, 9, 1, "gone-")
	acc := traffic.New()
	acc.SetChunk(4)
	want := map[key]traffic.Usage{}
	for i, u := range us {
		acc.Add(1, u.ID, 2, 5, 6)
		if i%3 == 1 {
			if err := a.DB.Delete(&model.User{}, u.ID).Error; err != nil {
				t.Fatal(err)
			}
			continue
		}
		want[key{u.ID, 1}] = traffic.Usage{Up: 5, Down: 6}
	}
	if err := acc.Flush(t.Context(), a.DB); err != nil {
		t.Fatal(err)
	}
	var su int64
	a.DB.Model(&model.StatUser{}).Count(&su)
	var sn model.StatNode
	a.DB.First(&sn)
	if su != 6 || sn.U != 9*5 || sn.D != 9*6 { // the node did carry the traffic
		t.Fatalf("stat_users rows = %d, stat_nodes = %+v", su, sn)
	}
	for _, before := range us {
		if _, ok := want[key{before.ID, 1}]; !ok {
			continue
		}
		var u model.User
		a.DB.First(&u, before.ID)
		if u.U-before.U != 10 || u.D-before.D != 12 {
			t.Fatalf("user %d: %d/%d, was %d/%d", u.ID, u.U, u.D, before.U, before.D)
		}
	}
}

// A user with traffic whose rate rounds to nothing still exists: nothing is added, the row is not dropped.
func TestFlushZeroRateKeepsStatistics(t *testing.T) {
	a := testutil.NewTestApp(t)
	u := testutil.CreateUser(t, a, "free@example.com")
	acc := traffic.New()
	acc.Add(1, u.ID, 0, 100, 200)
	if err := acc.Flush(t.Context(), a.DB); err != nil {
		t.Fatal(err)
	}
	var su model.StatUser
	if err := a.DB.First(&su, "user_id = ?", u.ID).Error; err != nil || su.U != 0 || su.Rate != 0 {
		t.Fatalf("%+v, %v", su, err)
	}
}
