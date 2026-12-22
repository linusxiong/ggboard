package timeequal

import "time"

type row struct {
	At     time.Time
	PaidAt *time.Time
}

func same(a, b row) bool {
	if a.At == b.At { // want timeequal
		return true
	}
	if a.At != (time.Time{}) { // want timeequal
		return false
	}
	return a.PaidAt == b.PaidAt || a.PaidAt == nil || a.At.Equal(b.At)
}
