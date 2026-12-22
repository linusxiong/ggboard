package user_test

import (
	"testing"

	usersvc "github.com/linusxiong/ggboard/internal/service/user"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// BenchmarkLookup is one user lookup of a subscription request: the whole row, and SubscriberColumns.
func BenchmarkLookup(b *testing.B) {
	a := testutil.NewTestApp(b)
	users := testutil.SeedUsers(b, a, 2000, 1, "bench-")
	svc := usersvc.New(a)
	run := func(name string, fn func(token string) error) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			defer testutil.ReportCPU(b)()
			for i := 0; b.Loop(); i++ {
				if err := fn(users[i%len(users)].Token); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	run("whole", func(t string) error { _, err := svc.FindByToken(b.Context(), t); return err })
	run("columns", func(t string) error { _, err := svc.SubscriberByToken(b.Context(), t); return err })
}
