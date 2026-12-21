package plansvc

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// clock is a time a test moves; the cache reads it from several goroutines.
type clock struct{ ns atomic.Int64 }

func (c *clock) now() time.Time          { return time.Unix(0, c.ns.Load()) }
func (c *clock) advance(d time.Duration) { c.ns.Add(int64(d)) }

// source is a plan table whose queries a test can hold back or fail.
type source struct {
	mu      sync.Mutex
	name    string
	err     error
	queries atomic.Int32
	gate    chan struct{} // when set, a query that has read its rows waits here
	reading chan struct{} // receives once per query that has read its rows, when gate is set
}

func (s *source) set(name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.name, s.err = name, err
}

func (s *source) query(ctx context.Context) ([]PublicView, error) {
	s.queries.Add(1)
	s.mu.Lock()
	name, err, gate, reading := s.name, s.err, s.gate, s.reading
	s.mu.Unlock()
	if gate != nil {
		reading <- struct{}{}
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	return []PublicView{{Name: name}}, nil
}

func (s *source) hold() (release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gate := make(chan struct{})
	s.gate, s.reading = gate, make(chan struct{}, 16)
	return func() {
		s.mu.Lock()
		s.gate = nil
		s.mu.Unlock()
		close(gate)
	}
}

func newTestCache(t *testing.T) (*GuestCache, *source, *clock) {
	t.Helper()
	src, clk := &source{name: "one"}, &clock{}
	clk.advance(time.Hour)
	c := newGuestCache(src.query, slog.New(slog.DiscardHandler))
	c.now = clk.now
	t.Cleanup(func() {
		if err := c.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return c, src, clk
}

func mustGet(t *testing.T, c *GuestCache) *GuestPlans {
	t.Helper()
	p, err := c.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func hasName(p *GuestPlans, name string) bool {
	return p != nil && p.Total == 1 && string(p.JSON) == string(mustJSON(name))
}

// eventually waits for a background refresh.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out: %s", what)
		}
	}
}

func TestGuestCacheAges(t *testing.T) {
	c, src, clk := newTestCache(t)
	first := mustGet(t, c)
	if !hasName(first, "one") {
		t.Fatalf("list = %s", first.JSON)
	}
	src.set("two", nil)
	clk.advance(guestFresh - 1)
	if p := mustGet(t, c); p != first || src.queries.Load() != 1 {
		t.Fatalf("a fresh list was read again (%d queries)", src.queries.Load())
	}

	// Older: the request gets the old list at once, the refresh runs behind it.
	release := src.hold()
	clk.advance(1)
	for range 5 {
		if p := mustGet(t, c); p != first {
			t.Fatalf("list = %s, want the previous one", p.JSON)
		}
	}
	release()
	eventually(t, "the refresh", func() bool { return hasName(mustGet(t, c), "two") })
	if n := src.queries.Load(); n != 2 {
		t.Fatalf("%d queries, want one refresh", n)
	}

	// Nobody asks: nothing runs. The first request after a long pause waits for the new list.
	src.set("three", nil)
	clk.advance(guestStale)
	time.Sleep(5 * time.Millisecond)
	if n := src.queries.Load(); n != 2 {
		t.Fatalf("%d queries while idle", n)
	}
	if p := mustGet(t, c); !hasName(p, "three") {
		t.Fatalf("after a pause: %s", p.JSON)
	}
}

// Equal content keeps the pointer: the landing page is not rewritten every 15 seconds.
func TestGuestCacheKeepsAnUnchangedList(t *testing.T) {
	c, src, clk := newTestCache(t)
	first := mustGet(t, c)
	clk.advance(guestStale)
	if p := mustGet(t, c); p != first || src.queries.Load() != 2 {
		t.Fatalf("pointer changed or no refresh (%d queries)", src.queries.Load())
	}
	c.Invalidate()
	if p := mustGet(t, c); p != first || src.queries.Load() != 3 {
		t.Fatalf("after Invalidate: pointer changed or no refresh (%d queries)", src.queries.Load())
	}
}

// A query that read the rows before a write and ends after Invalidate must not bring the old list back
// (MISTAKES #242), neither for later requests nor for one that started after the write.
func TestGuestCacheInvalidateDuringAQuery(t *testing.T) {
	c, src, _ := newTestCache(t)
	release := src.hold()
	before := make(chan *GuestPlans, 1)
	go func() {
		p, err := c.Get(context.Background())
		if err != nil {
			t.Error(err)
		}
		before <- p
	}()
	<-src.reading // it has read "one"
	src.set("two", nil)
	c.Invalidate()
	after := make(chan *GuestPlans, 1)
	go func() {
		p, err := c.Get(context.Background())
		if err != nil {
			t.Error(err)
		}
		after <- p
	}()
	time.Sleep(5 * time.Millisecond) // it joins the running query
	release()
	if p := <-after; !hasName(p, "two") {
		t.Fatalf("a request after the write got %s", p.JSON)
	}
	<-before
	if p := mustGet(t, c); !hasName(p, "two") {
		t.Fatalf("later: %s", p.JSON)
	}
}

func TestGuestCacheFailures(t *testing.T) {
	c, src, clk := newTestCache(t)
	broken := errors.New("database is gone")
	src.set("one", broken)
	if _, err := c.Get(t.Context()); !errors.Is(err, broken) {
		t.Fatalf("without any list: %v", err)
	}
	for range 10 {
		if p := c.Within(time.Second); p != nil {
			t.Fatalf("list = %s", p.JSON)
		}
	}
	if n := src.queries.Load(); n != 1 {
		t.Fatalf("%d queries within a second of a failure", n)
	}
	src.set("one", nil)
	clk.advance(guestRetry)
	first := mustGet(t, c)

	// A list that is only old outlives an outage, one a write made wrong does not.
	src.set("two", broken)
	clk.advance(24 * time.Hour)
	if p := mustGet(t, c); p != first {
		t.Fatalf("during an outage: %s", p.JSON)
	}
	c.Invalidate()
	if _, err := c.Get(t.Context()); !errors.Is(err, broken) {
		t.Fatalf("after a write: %v", err)
	}
	src.set("two", nil)
	c.Invalidate() // another write is not held up by the pause after the failure
	if p := mustGet(t, c); !hasName(p, "two") {
		t.Fatalf("after the outage: %s", p.JSON)
	}
}

// A page waits for a slow query only so long, whoever it belongs to; the query goes on and fills the cache.
func TestGuestCacheWithin(t *testing.T) {
	c, src, clk := newTestCache(t)
	release := src.hold()
	start := time.Now()
	if p := c.Within(20 * time.Millisecond); p != nil {
		t.Fatalf("list = %s", p.JSON)
	}
	clk.advance(time.Hour) // the query has been running longer than any page waits
	if p := c.Within(10 * time.Second); p != nil {
		t.Fatalf("list = %s", p.JSON)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("waited %v", d)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Get(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a client that left: %v", err)
	}
	release()
	eventually(t, "the query to end", func() bool { return c.current() != nil })
	if n := src.queries.Load(); n != 1 {
		t.Fatalf("%d queries", n)
	}
}

func TestGuestCacheStopCancelsTheQuery(t *testing.T) {
	c, src, _ := newTestCache(t)
	defer src.hold()()
	got := make(chan error, 1)
	go func() {
		_, err := c.Get(context.Background())
		got <- err
	}()
	<-src.reading
	if err := c.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-got; err == nil {
		t.Fatal("no error after Stop")
	}
	if _, err := c.Get(t.Context()); !errors.Is(err, errGuestStopped) && !errors.Is(err, context.Canceled) {
		t.Fatalf("Get after Stop: %v", err)
	}
	if p := c.Within(time.Second); p != nil {
		t.Fatalf("Within after Stop: %s", p.JSON)
	}
}

// A panic in the query (outside the recovery middleware) is an error, not the end of the process.
func TestGuestCacheQueryPanics(t *testing.T) {
	c, _, _ := newTestCache(t)
	c.query = func(context.Context) ([]PublicView, error) { panic("boom") }
	if _, err := c.Get(t.Context()); err == nil {
		t.Fatal("no error")
	}
}

// Readers during writes: once a write returned from Invalidate, no request that starts later sees the older list.
func TestGuestCacheConcurrent(t *testing.T) {
	c, src, clk := newTestCache(t)
	var newest atomic.Int64
	names := []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}
	src.set(names[0], nil)
	c.Invalidate()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				min := newest.Load()
				p, err := c.Get(context.Background())
				if err != nil {
					t.Error(err)
					return
				}
				for i := range min {
					if hasName(p, names[i]) {
						t.Errorf("got %s after write %d", p.JSON, min)
						return
					}
				}
			}
		})
	}
	for i := 1; i < len(names); i++ {
		src.set(names[i], nil)
		c.Invalidate()
		newest.Store(int64(i))
		clk.advance(guestFresh)
		time.Sleep(2 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
}

func TestGuestCacheOfAnApp(t *testing.T) {
	a := testutil.NewTestApp(t)
	c := GuestCacheOf(a)
	if p := mustGet(t, c); string(p.JSON) != "[]" || p.Total != 0 {
		t.Fatalf("empty list = %s, %d", p.JSON, p.Total)
	}
	if err := a.DB.Create(&model.Plan{Name: "Basic", Show: true, Sell: true}).Error; err != nil {
		t.Fatal(err)
	}
	InvalidateGuest(a)
	if p := mustGet(t, c); p.Total != 1 {
		t.Fatalf("after a write: %s", p.JSON)
	}
}

func mustJSON(name string) []byte {
	b, err := json.Marshal([]PublicView{{Name: name}})
	if err != nil {
		panic(err)
	}
	return b
}
