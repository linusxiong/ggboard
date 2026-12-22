package slogpointer

import (
	"log/slog"
	"time"
)

type order struct {
	PlanID *uint64
	Note   *string
	PaidAt *time.Time
}

func write(log *slog.Logger, o *order) {
	log.Info("order", "plan_id", o.PlanID, "paid_at", o.PaidAt) // want slogpointer
	slog.Warn("order", slog.Any("note", o.Note))                // want slogpointer
	log.With("plan_id", *o.PlanID).Info("order", "order", o)
}
