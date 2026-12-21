package plansvc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/linusxiong/ggboard/internal/app"
)

const (
	// guestFresh is how long the public plan list is served without looking at the database. Seats are taken and freed
	// without a plan write (a payment, an expiry), so an older list is refreshed behind the next request for it.
	guestFresh = 15 * time.Second
	// guestStale is the age at which a request waits for the refresh instead: after a quiet night the first visitor must
	// not see last evening's plans.
	guestStale = 5 * time.Minute
	// guestRetry is the pause after a failed query.
	guestRetry = time.Second
	// guestQueryLimit bounds one query.
	guestQueryLimit = 10 * time.Second
)

var errGuestStopped = errors.New("plansvc: shutting down")

// GuestPlans is the public plan list (GET /guest/plans) at one moment. It is never modified, and a refresh that finds
// the same plans keeps the same *GuestPlans, so whoever derives something from it can compare the pointer.
type GuestPlans struct {
	JSON  []byte // the encoded []PublicView
	Total int
}

// GuestCache keeps one GuestPlans in memory for GET /guest/plans and the landing page.
//
// Every admin write to a plan calls Invalidate after its commit. An entry carries the generation that was current before
// its query started and is only served while that generation is current, so a query that began before the write and ends
// after Invalidate cannot bring the old list back.
type GuestCache struct {
	query func(context.Context) ([]PublicView, error)
	now   func() time.Time
	log   *slog.Logger

	gen atomic.Uint64
	cur atomic.Pointer[guestEntry]

	mu      sync.Mutex
	flight  *guestFlight // the running query, nil when none runs
	failed  time.Time    // when the last query failed
	err     error        // why; nil after a query that succeeded
	failGen uint64

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

type guestEntry struct {
	plans *GuestPlans
	gen   uint64
	at    time.Time
}

type guestFlight struct {
	done    chan struct{}
	started time.Time
}

// GuestCacheOf returns the cache of a, or nil once a is closed.
func GuestCacheOf(a *app.App) *GuestCache {
	c, _ := a.Component("plansvc.guest", func() any {
		return newGuestCache(func(ctx context.Context) ([]PublicView, error) {
			return ListForGuest(ctx, a.DB, time.Now())
		}, a.Log)
	}).(*GuestCache)
	return c
}

// InvalidateGuest makes the next request for the public plan list read it again. Call it after the commit of every
// change to plans.
func InvalidateGuest(a *app.App) {
	if c := GuestCacheOf(a); c != nil {
		c.Invalidate()
	}
}

func newGuestCache(query func(context.Context) ([]PublicView, error), log *slog.Logger) *GuestCache {
	c := &GuestCache{query: query, now: time.Now, log: log}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	return c
}

// Invalidate drops the list: requests that start from now on wait for a query that started after this call.
func (c *GuestCache) Invalidate() { c.gen.Add(1) }

// Stop cancels a running query and waits for it (app.Stopper).
func (c *GuestCache) Stop(ctx context.Context) error {
	c.mu.Lock() // no query starts after this
	c.cancel()
	c.mu.Unlock()
	done := make(chan struct{})
	go func() { c.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Get returns the current list. It queries the database only when there is no list yet, after Invalidate, or when the
// list is older than guestStale; from guestFresh on it returns the list and refreshes it in the background.
func (c *GuestCache) Get(ctx context.Context) (*GuestPlans, error) {
	for {
		e := c.current()
		if e != nil {
			age := c.now().Sub(e.at)
			if age < guestFresh {
				return e.plans, nil
			}
			if age < guestStale {
				_, _ = c.start()
				return e.plans, nil
			}
		}
		f, err := c.start()
		if err != nil {
			if e != nil {
				return e.plans, nil // the database does not answer: better old than nothing
			}
			return nil, err
		}
		select {
		case <-f.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Within is Get for a page that must not wait long: it returns nil when there is no current list, or when the query for
// it does not end within d of its start (many visitors waiting for one slow query wait d once, not each).
func (c *GuestCache) Within(d time.Duration) *GuestPlans {
	if e := c.current(); e != nil && c.now().Sub(e.at) < guestFresh {
		return e.plans // the usual case, without a timer
	}
	c.mu.Lock()
	if f := c.flight; f != nil {
		d -= c.now().Sub(f.started)
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(c.ctx, max(d, 0))
	defer cancel()
	p, err := c.Get(ctx)
	if err != nil {
		return nil
	}
	return p
}

// current returns the entry unless it was invalidated.
func (c *GuestCache) current() *guestEntry {
	// The entry first: if Invalidate runs between the two reads, the entry looks old, never the other way round.
	e := c.cur.Load()
	if e == nil || e.gen != c.gen.Load() {
		return nil
	}
	return e
}

// start returns the running query, or starts one. After a failure it returns the error for guestRetry.
func (c *GuestCache) start() (*guestFlight, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ctx.Err() != nil {
		return nil, errGuestStopped
	}
	if c.flight != nil {
		return c.flight, nil
	}
	gen := c.gen.Load() // before the query
	if c.err != nil && c.failGen == gen && c.now().Sub(c.failed) < guestRetry {
		return nil, c.err
	}
	f := &guestFlight{done: make(chan struct{}), started: c.now()}
	c.flight = f
	c.wg.Go(func() { c.load(f, gen) })
	return f, nil
}

func (c *GuestCache) load(f *guestFlight, gen uint64) {
	// Not the context of the request that happened to come first: others wait for the same query.
	ctx, cancel := context.WithTimeout(c.ctx, guestQueryLimit)
	defer cancel()
	at := c.now()
	plans, err := c.read(ctx)

	c.mu.Lock()
	defer c.mu.Unlock()
	c.flight = nil
	c.err = err
	if err != nil {
		c.failed, c.failGen = c.now(), gen
		if c.ctx.Err() == nil {
			c.log.Error("reading the public plan list failed", "err", err)
		}
	} else {
		if old := c.cur.Load(); old != nil && old.plans.Total == plans.Total && bytes.Equal(old.plans.JSON, plans.JSON) {
			plans = old.plans
		}
		c.cur.Store(&guestEntry{plans: plans, gen: gen, at: at})
	}
	close(f.done)
}

func (c *GuestCache) read(ctx context.Context) (p *GuestPlans, err error) {
	defer func() { // this runs outside the HTTP recovery middleware
		if r := recover(); r != nil {
			p, err = nil, fmt.Errorf("plansvc: panic: %v", r)
		}
	}()
	plans, err := c.query(ctx)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(plans)
	if err != nil {
		return nil, err
	}
	return &GuestPlans{JSON: b, Total: len(plans)}, nil
}
