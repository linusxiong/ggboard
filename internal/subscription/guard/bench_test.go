package guard_test

import (
	"fmt"
	"testing"

	"github.com/linusxiong/ggboard/internal/subscription/guard"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// BenchmarkFlushAccess writes a full buffer: 10,000 fetches of 2,000 users. "known" fetches come from addresses the
// detector has seen; every fetch of "new" comes from a new one, so every user is counted again.
func BenchmarkFlushAccess(b *testing.B) {
	a := testutil.NewTestApp(b, testutil.WithSettings(map[string]any{"subscribe_leak_max_ips": 1000}))
	users := testutil.SeedUsers(b, a, 2000, 1, "bench-")
	round := 0
	for _, name := range []string{"known", "new"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			defer testutil.ReportCPU(b)()
			for b.Loop() {
				b.StopTimer()
				if name == "new" {
					round++
				}
				for i := range guard.MaxBuffered {
					u := &users[i%len(users)]
					guard.Record(a, guard.Access{UserID: u.ID, Token: u.Token, IP: fmt.Sprintf("10.%d.%d.%d", round>>8, round&255, i%5), UserAgent: "mihomo/1.19.27", Format: "clash-meta"})
				}
				b.StartTimer()
				if err := guard.FlushAccess(b.Context(), a); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
