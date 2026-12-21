package node_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/linusxiong/ggboard/internal/api/node"
	nodesvc "github.com/linusxiong/ggboard/internal/service/node"
	usersvc "github.com/linusxiong/ggboard/internal/service/user"
	"github.com/linusxiong/ggboard/internal/testutil"
)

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

const benchToken = "bench-token-bench-token-bench-token"

// BenchmarkPush sends UniProxy traffic reports of 1,000 users from 50 nodes in parallel (docs/perf/README.md,
// scenario node_push).
func BenchmarkPush(b *testing.B) {
	a := testutil.NewTestApp(b, testutil.WithSettings(map[string]any{"server_token": benchToken}))
	users := testutil.SeedUsers(b, a, 10000, 1, "bench-")
	nodes := testutil.SeedNodes(b, a, 50, 1)
	testutil.LogToFile(b, a)
	r := testutil.NewRouterWith(b, a, node.Register)
	bodies := make([]string, 10)
	for i := range bodies {
		var sb strings.Builder
		for j, u := range users[i*1000 : (i+1)*1000] {
			sb.WriteString(map[bool]string{true: "{", false: ","}[j == 0])
			fmt.Fprintf(&sb, `"%d":[%d,%d]`, u.ID, 1<<20+j, 5<<20+j)
		}
		bodies[i] = sb.String() + "}"
	}
	var next atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	defer testutil.ReportCPU(b)()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			n := next.Add(1)
			nd := &nodes[int(n)%len(nodes)]
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/server/UniProxy/push?token=%s&node_id=%d", benchToken, nd.ID),
				strings.NewReader(bodies[int(n)%len(bodies)]))
			w := &discardWriter{h: http.Header{}}
			r.ServeHTTP(w, req)
			if w.status != http.StatusOK {
				b.Errorf("status %d", w.status)
				return
			}
		}
	})
}

// BenchmarkUserList serves the 10,000-user list to 50 nodes: "304" is the normal poll, "full" a cached full body,
// "rebuild" the round of polls after a user changed (every cached list is dropped, then all 50 nodes fetch).
func BenchmarkUserList(b *testing.B) {
	a := testutil.NewTestApp(b, testutil.WithSettings(map[string]any{"server_token": benchToken}))
	testutil.SeedUsers(b, a, 10000, 1, "bench-")
	nodes := testutil.SeedNodes(b, a, 50, 1)
	testutil.LogToFile(b, a)
	r := testutil.NewRouterWith(b, a, node.Register)
	get := func(nd uint64, etag string) *discardWriter {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/server/UniProxy/user?token=%s&node_id=%d", benchToken, nd), nil)
		req.Header.Set("Accept-Encoding", "gzip")
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		w := &discardWriter{h: http.Header{}}
		r.ServeHTTP(w, req)
		return w
	}
	etag := get(nodes[0].ID, "").h.Get("ETag")
	for _, c := range []struct {
		name, etag string
		want       int
	}{{"304", etag, http.StatusNotModified}, {"full", "", http.StatusOK}} {
		b.Run(c.name, func(b *testing.B) {
			var next atomic.Int64
			b.ReportAllocs()
			defer testutil.ReportCPU(b)()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if w := get(nodes[int(next.Add(1))%len(nodes)].ID, c.etag); w.status != c.want {
						b.Errorf("status %d", w.status)
						return
					}
				}
			})
		})
	}
	b.Run("rebuild", func(b *testing.B) {
		b.ReportAllocs()
		defer testutil.ReportCPU(b)()
		for b.Loop() {
			usersvc.New(a).InvalidateNodeUsers()
			for i := range nodes {
				if w := get(nodes[i].ID, ""); w.status != http.StatusOK {
					b.Fatalf("status %d", w.status)
				}
			}
		}
	})
	b.Run("alivelist", func(b *testing.B) {
		svc := nodesvc.New(a)
		res, err := svc.Resolve(b.Context(), nodes[0].ID)
		if err != nil {
			b.Fatal(err)
		}
		for i := range nodes {
			alive := map[uint64][]string{}
			for u := range uint64(1000) {
				alive[u*10+uint64(i%10)+1] = []string{fmt.Sprintf("192.0.2.%d", u%250), fmt.Sprintf("198.51.100.%d", u%250)}
			}
			a.Online.SetNodeAlive(nodes[i].ID, alive)
		}
		b.ReportAllocs()
		b.ResetTimer()
		defer testutil.ReportCPU(b)()
		for b.Loop() {
			if _, err := svc.AliveList(b.Context(), res); err != nil {
				b.Fatal(err)
			}
		}
	})
}
