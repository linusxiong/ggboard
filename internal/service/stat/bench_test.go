package statsvc_test

import (
	"testing"
	"time"

	statsvc "github.com/linusxiong/ggboard/internal/service/stat"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// BenchmarkOverview is the dashboard of a panel with 20,000 users and 100,000 orders of the last 400 days, a third of
// them with a commission, nearly all settled.
func BenchmarkOverview(b *testing.B) {
	a := testutil.NewTestApp(b)
	testutil.SeedUsers(b, a, 20_000, 1, "bench-")
	if err := a.DB.Exec(`INSERT INTO orders (trade_no, user_id, plan_id, invite_user_id, type, period, total_amount, status,
			commission_status, commission_balance, paid_at, created_at, updated_at)
		WITH RECURSIVE s(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM s WHERE i < 99999),
			o AS (SELECT i, strftime('%Y-%m-%d %H:%M:%S+00:00', 'now', '-' || (i % 400) || ' days') AS at FROM s)
		SELECT printf('B%031d', i), 1 + i % 20000, 1, CASE WHEN i % 3 = 0 THEN 1 + i % 500 END, 1, 'month', 1000,
			CASE i % 10 WHEN 0 THEN 0 WHEN 1 THEN 2 WHEN 2 THEN 2 ELSE 3 END,
			CASE WHEN i % 3 = 0 AND i % 50 > 0 THEN 2 ELSE 0 END, CASE WHEN i % 3 = 0 THEN 100 ELSE 0 END,
			CASE WHEN i % 10 > 2 THEN at END, at, at FROM o`).Error; err != nil {
		b.Fatal(err)
	}
	s := statsvc.New(a)
	defer testutil.ReportCPU(b)()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.Overview(b.Context(), time.Now()); err != nil {
			b.Fatal(err)
		}
	}
}
