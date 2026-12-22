package guard

import (
	"context"
	"time"

	"github.com/linusxiong/ggboard/internal/app"
)

// The access log is written by JobAccessFlush every 10 seconds and, when many subscriptions are fetched, by the
// flusher in between; it is trimmed by JobAccessPrune once a day.
func init() {
	app.RegisterJob(JobAccessFlush, "@every 10s", FlushAccess)
	app.RegisterJob(JobAccessPrune, "37 4 * * *", func(ctx context.Context, a *app.App) error {
		return PruneAccess(ctx, a, time.Now())
	})
	app.RegisterStartHook("subscription_access", func(a *app.App) {
		a.Component("subscription_access_flusher", func() any { return startFlusher(a) })
	})
}

// flusher writes the buffer as soon as earlyFlush rows wait: at thousands of fetches a second it would be full, and
// drop rows, long before the job's next run. On shutdown it writes what is left.
type flusher struct {
	a      *app.App
	stop   chan struct{}
	cancel context.CancelFunc // aborts the flush in progress
	done   chan struct{}
}

func startFlusher(a *app.App) *flusher {
	ctx, cancel := context.WithCancel(context.Background())
	f := &flusher{a: a, stop: make(chan struct{}), cancel: cancel, done: make(chan struct{})}
	r := recorderOf(a)
	go func() {
		defer close(f.done)
		for {
			select {
			case <-f.stop:
				return
			case <-r.wake:
			}
			if err := FlushAccess(ctx, a); err != nil {
				a.Log.Error("subscription access log: flush failed", "err", err)
				// The rows are back in the buffer, so the next fetch wakes the flusher again: not at once.
				select {
				case <-f.stop:
				case <-time.After(time.Second):
				}
			}
		}
	}()
	return f
}

// Stop ends the flusher and stores the buffered rows. A flush in progress finishes first: its rows would not fit
// back into a full buffer. Leak detection does not run for the last rows: it needs the mail and notification queues,
// which are stopping too, and counts them with the user's next fetch.
func (f *flusher) Stop(ctx context.Context) error {
	defer f.cancel()
	close(f.stop)
	select {
	case <-f.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	_, err := recorderOf(f.a).flush(ctx, f.a)
	return err
}
