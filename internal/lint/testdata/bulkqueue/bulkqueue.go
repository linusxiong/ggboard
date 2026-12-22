package bulkqueue

import (
	"context"
	"errors"

	"github.com/linusxiong/ggboard/internal/app"
	"github.com/linusxiong/ggboard/internal/mail"
	"github.com/linusxiong/ggboard/internal/notify"
	"github.com/linusxiong/ggboard/internal/service/maintenance"
)

func remindAll(ctx context.Context, a *app.App, q *mail.Queue, to []string) error {
	for _, addr := range to {
		if err := q.SendTemplate(addr, mail.TplNotify, nil); err != nil { // want bulkqueue
			return err
		}
	}
	for range to {
		notify.Emit(a, notify.Event{}) // want bulkqueue
	}

	for _, addr := range to {
		if err := maintenance.Enqueue(ctx, q, mail.Message{To: addr}); err != nil {
			return err
		}
	}
	for i, addr := range to {
		if err := q.Enqueue(mail.Message{To: addr}); errors.Is(err, mail.ErrQueueFull) {
			return resume(ctx, q, to[i:])
		}
	}
	for _, addr := range to {
		func() { _ = q.Enqueue(mail.Message{To: addr}) }() // a function of its own: judged where it is called
	}
	return q.Enqueue(mail.Message{To: to[0]})
}

func resume(context.Context, *mail.Queue, []string) error { return nil }
