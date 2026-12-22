package guard

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/subscription"
	"github.com/linusxiong/ggboard/internal/testutil"
)

func stored(t *testing.T, a *app.App) int64 {
	t.Helper()
	var n int64
	if err := a.DB.Model(&model.SubscriptionAccess{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// More fetches than the buffer holds arrive between two runs of the job: the flusher writes them in time, and
// stopping it writes the rest.
func TestFlusherKeepsUpAndStoresTheRest(t *testing.T) {
	a := testutil.NewTestApp(t)
	f := startFlusher(a)
	const total = MaxBuffered*3/2 + 123
	var wg sync.WaitGroup
	for g := range 3 {
		wg.Go(func() {
			for i := g; i < total; i += 3 {
				for Pending(a) > MaxBuffered*4/5 { // a slow machine under the race detector
					time.Sleep(time.Millisecond)
				}
				Record(a, Access{UserID: uint64(i%50 + 1), Token: "t", IP: "192.0.2.1", UserAgent: "x/1", Format: "v2ray"})
			}
		})
	}
	wg.Wait()
	if err := f.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := stored(t, a); n != total || Pending(a) != 0 {
		t.Fatalf("stored %d of %d rows, %d pending", n, total, Pending(a))
	}
	select {
	case <-f.done:
	default:
		t.Fatal("the flusher still runs")
	}
}

// Several callers flush while rows arrive: every row is stored once, and whoever returns finds the rows recorded
// before its call.
func TestConcurrentFlushes(t *testing.T) {
	a := testutil.NewTestApp(t)
	var wg sync.WaitGroup
	const workers, each = 6, 40
	for w := range uint64(workers) {
		wg.Go(func() {
			for i := range each {
				Record(a, Access{UserID: w + 1, Token: "t", IP: fmt.Sprintf("192.0.2.%d", i), UserAgent: "x/1", Format: "v2ray"})
				if err := FlushAccess(t.Context(), a); err != nil {
					t.Error(err)
				}
				var n int64
				a.DB.Model(&model.SubscriptionAccess{}).Where("user_id = ?", w+1).Count(&n)
				if n != int64(i+1) {
					t.Errorf("worker %d: %d rows visible after its flush, want %d", w, n, i+1)
				}
			}
		})
	}
	wg.Wait()
	if n := stored(t, a); n != workers*each {
		t.Fatalf("stored %d rows, want %d", n, workers*each)
	}
}

// One query covers many users: each (user, token) is still judged on its own, only when something new was fetched
// with it.
func TestLeakDetectionManyUsers(t *testing.T) {
	a := testutil.NewTestApp(t, testutil.WithSettings(map[string]any{"subscribe_leak_max_ips": 2}))
	users := testutil.SeedUsers(t, a, leakChunk+50, 1, "leak-")
	leaked := map[uint64]int{}
	prev := subscription.LeakHook
	subscription.LeakHook = func(_ *app.App, u *model.User, distinct int) { leaked[u.ID] += distinct }
	t.Cleanup(func() { subscription.LeakHook = prev })
	want := map[uint64]int{}
	for i, u := range users {
		ips := 1 + i%4
		for ip := range ips {
			Record(a, Access{UserID: u.ID, Token: u.Token, IP: fmt.Sprintf("192.0.2.%d", ip), UserAgent: "x/1", Format: "v2ray"})
			// An earlier token of the user was seen from two more addresses: they do not add up.
			Record(a, Access{UserID: u.ID, Token: "old", IP: fmt.Sprintf("198.51.100.%d", ip%2), UserAgent: "x/1", Format: "v2ray"})
		}
		if ips > 2 {
			want[u.ID] = ips
		}
	}
	for range 2 { // the second flush has nothing new
		if err := FlushAccess(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	if len(leaked) != len(want) {
		t.Fatalf("%d users reported, want %d", len(leaked), len(want))
	}
	for id, n := range want {
		if leaked[id] != n {
			t.Errorf("user %d: %d addresses reported, want %d (once)", id, leaked[id], n)
		}
	}
}
