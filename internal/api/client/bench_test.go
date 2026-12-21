package client

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/linusxiong/ggboard/internal/httpx"
	"github.com/linusxiong/ggboard/internal/subscription/guard"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// discardWriter is a ResponseWriter that only counts, so the benchmark measures the server and not a recorder.
type discardWriter struct {
	h      http.Header
	status int
	n      int
}

func (w *discardWriter) Header() http.Header { return w.h }
func (w *discardWriter) WriteHeader(s int)   { w.status = s }
func (w *discardWriter) Write(b []byte) (int, error) {
	w.n += len(b)
	return len(b), nil
}

// BenchmarkSubscribe runs whole subscription requests (middleware, token lookup, generation, gzip, log lines) for
// 2,000 users and 50 nodes, in parallel like the load test (docs/perf/README.md, scenarios sub_*).
func BenchmarkSubscribe(b *testing.B) {
	a := testutil.NewTestApp(b)
	users := testutil.SeedUsers(b, a, 2000, 1, "bench-")
	testutil.SeedNodes(b, a, 50, 1)
	testutil.LogToFile(b, a)
	r := httpx.NewEngine(a)
	open := &limits{token: httpx.NewLimiter(rate.Inf, 1), miss: httpx.NewLimiter(rate.Inf, 1)}
	r.GET("/s", subscribe(a, open, func(c *gin.Context) string { return c.Query("token") }, false))

	for _, c := range []struct{ name, query, inm string }{
		{"v2ray", "&flag=v2ray", ""},
		{"clash-meta", "&flag=clash-meta&profile=standard", ""},
		{"singbox", "&flag=sing-box&profile=standard", ""},
		{"surge", "&flag=surge&profile=standard", ""},
	} {
		b.Run(c.name, func(b *testing.B) {
			var next atomic.Int64
			b.ReportAllocs()
			done := testutil.ReportCPU(b)
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					u := &users[int(next.Add(1))%len(users)]
					req := httptest.NewRequest(http.MethodGet, "/s?token="+u.Token+c.query, nil)
					req.Header.Set("Accept-Encoding", "gzip")
					req.Header.Set("User-Agent", "bench/1.0")
					w := &discardWriter{h: http.Header{}}
					r.ServeHTTP(w, req)
					if w.status != http.StatusOK || w.n < 1000 {
						b.Errorf("status %d, %d bytes", w.status, w.n)
						return
					}
				}
			})
			b.StopTimer()
			done()
			_ = guard.FlushAccess(b.Context(), a)
			b.StartTimer()
		})
	}
}
