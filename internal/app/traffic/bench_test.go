package traffic_test

import (
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/app/traffic"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// BenchmarkFlush writes one window of users × nodes pairs. "insert" is the first flush of a day (every stat_users
// row is new), "update" a later one (every row exists).
func BenchmarkFlush(b *testing.B) {
	for _, c := range []struct{ users, nodes int }{{1000, 1}, {2000, 10}, {10000, 10}} {
		b.Run(fmt.Sprintf("update/users=%d/nodes=%d", c.users, c.nodes), func(b *testing.B) {
			a := testutil.NewTestApp(b)
			users := testutil.SeedUsers(b, a, c.users, 1, "bench-")
			fill := func() {
				for n := range c.nodes {
					for i := range users {
						a.Traffic.Add(uint64(n+1), users[i].ID, 1, 1<<20, 5<<20)
					}
				}
			}
			fill()
			if err := a.FlushTraffic(b.Context()); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			var cpu time.Duration
			b.ResetTimer()
			for range b.N {
				b.StopTimer()
				fill()
				b.StartTimer()
				start := testutil.ProcessCPU()
				if err := a.FlushTraffic(b.Context()); err != nil {
					b.Fatal(err)
				}
				cpu += testutil.ProcessCPU() - start
			}
			b.ReportMetric(float64(cpu)/float64(b.N), "cpu-ns/op")
		})
		b.Run(fmt.Sprintf("insert/users=%d/nodes=%d", c.users, c.nodes), func(b *testing.B) {
			a := testutil.NewTestApp(b)
			users := testutil.SeedUsers(b, a, c.users, 1, "bench-")
			b.ReportAllocs()
			var cpu time.Duration
			b.ResetTimer()
			for range b.N {
				b.StopTimer()
				if err := a.DB.Exec("DELETE FROM stat_users").Error; err != nil {
					b.Fatal(err)
				}
				for n := range c.nodes {
					for i := range users {
						a.Traffic.Add(uint64(n+1), users[i].ID, 1, 1<<20, 5<<20)
					}
				}
				b.StartTimer()
				start := testutil.ProcessCPU()
				if err := a.FlushTraffic(b.Context()); err != nil {
					b.Fatal(err)
				}
				cpu += testutil.ProcessCPU() - start
			}
			b.ReportMetric(float64(cpu)/float64(b.N), "cpu-ns/op")
		})
	}
}

// BenchmarkAdd adds reports of 1,000 users from 50 nodes concurrently (one op = one report).
func BenchmarkAdd(b *testing.B) {
	a := testutil.NewTestApp(b)
	report := make(map[uint64]traffic.Usage, 1000)
	for u := range uint64(1000) {
		report[u+1] = traffic.Usage{Up: 1 << 20, Down: 5 << 20}
	}
	var next atomic.Uint64
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			a.Traffic.AddReport(next.Add(1)%50+1, 1, report)
		}
	})
}

// BenchmarkWriterDuringFlush measures how long a one-row write waits while a full window of 10,000 users × 50 nodes
// (500,000 pairs) is flushed: the flush's own duration (ns/op), and the median, 99th percentile and longest wait of
// a writer that updates one user every 5 ms.
func BenchmarkWriterDuringFlush(b *testing.B) {
	a := testutil.NewTestApp(b)
	users := testutil.SeedUsers(b, a, 10000, 1, "bench-")
	fill := func() {
		for n := range 50 {
			for i := range users {
				a.Traffic.Add(uint64(n+1), users[i].ID, 1, 1<<20, 5<<20)
			}
		}
	}
	var waits []time.Duration
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		fill()
		done := make(chan struct{})
		b.StartTimer()
		go func() {
			defer close(done)
			if err := a.FlushTraffic(b.Context()); err != nil {
				b.Error(err)
			}
		}()
	writer:
		for {
			select {
			case <-done:
				break writer
			case <-time.After(5 * time.Millisecond):
				t0 := time.Now()
				if err := a.DB.Exec("UPDATE users SET last_login_ip = '192.0.2.1' WHERE id = ?", users[0].ID).Error; err != nil {
					b.Fatal(err)
				}
				waits = append(waits, time.Since(t0))
			}
		}
	}
	b.StopTimer()
	slices.Sort(waits)
	ms := func(q float64) float64 { return float64(waits[int(q*float64(len(waits)-1))]) / 1e6 }
	b.ReportMetric(ms(0.5), "wait-p50-ms")
	b.ReportMetric(ms(0.99), "wait-p99-ms")
	b.ReportMetric(ms(1), "wait-max-ms")
}
