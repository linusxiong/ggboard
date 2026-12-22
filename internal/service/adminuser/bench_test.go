package adminuser_test

import (
	"testing"
	"time"

	"github.com/linusxiong/ggboard/internal/service/adminuser"
	"github.com/linusxiong/ggboard/internal/testutil"
)

// BenchmarkGenerate creates 500 users in one call: the widest rows that are inserted in bulk.
func BenchmarkGenerate(b *testing.B) {
	a := testutil.NewTestApp(b)
	s := adminuser.New(a)
	defer testutil.ReportCPU(b)()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := s.GenerateWithDB(a.DB, adminuser.GenerateInput{Count: 500, EmailSuffix: "example.com"}, time.Now()); err != nil {
			b.Fatal(err)
		}
	}
}
