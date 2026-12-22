//go:build integration

// The bulk statements of a flush on real PostgreSQL / MySQL servers (testutil.OnServer):
//
//	GGBOARD_IT_POSTGRES_DSN='postgres://postgres:test@127.0.0.1:55491/postgres?sslmode=disable' \
//	GGBOARD_IT_MYSQL_DSN='root:test@tcp(127.0.0.1:55492)/' \
//	go test -tags integration -run Integration ./internal/app/traffic/
package traffic_test

import (
	"math"
	"testing"

	"github.com/linusxiong/ggboard/internal/app/traffic"
	"github.com/linusxiong/ggboard/internal/config"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/testutil"
)

func TestIntegrationFlush(t *testing.T) {
	for _, driver := range []string{config.DriverPostgres, config.DriverMySQL} {
		t.Run(driver, func(t *testing.T) {
			a := testutil.NewTestApp(t, testutil.OnServer(t, driver))
			us := testutil.SeedUsers(t, a, 1200, 1, "it-") // three statements
			acc := traffic.New()
			want := map[key]traffic.Usage{}
			for round := range int64(3) { // insert, then two upserts
				for i := range us {
					for n := range uint64(2) {
						v := traffic.Usage{Up: int64(i)*3 + 1<<33, Down: int64(n) + round}
						acc.Add(n+1, us[i].ID, 2, v.Up, v.Down)
						w := want[key{us[i].ID, n + 1}]
						want[key{us[i].ID, n + 1}] = traffic.Usage{Up: w.Up + v.Up, Down: w.Down + v.Down}
					}
				}
				if err := acc.Flush(t.Context(), a.DB); err != nil {
					t.Fatal(err)
				}
			}
			checkTotals(t, a.DB, us, want)

			// Exact above 2^53 and saturating, for stored and added values; unknown users and a zero rate.
			big, neg, gone, free := us[0], us[1], us[2], us[3]
			a.DB.Model(&model.User{}).Where("id = ?", big.ID).UpdateColumns(map[string]any{"u": int64(1<<60 + 1), "d": int64(math.MaxInt64 - 3)})
			a.DB.Model(&model.User{}).Where("id = ?", neg.ID).UpdateColumn("u", -5)
			a.DB.Delete(&model.User{}, gone.ID)
			var freeBefore model.User
			a.DB.First(&freeBefore, free.ID)
			acc.Add(9, big.ID, 1, 2, 10)
			acc.Add(9, neg.ID, 1, 7, 0)
			acc.Add(9, gone.ID, 1, 7, 7)
			acc.Add(9, 1<<40, 1, 7, 7)
			acc.Add(9, 1<<63, 1, 7, 7)
			acc.Add(9, free.ID, 0, 100, 100)
			if err := acc.Flush(t.Context(), a.DB); err != nil {
				t.Fatal(err)
			}
			var gotBig, gotNeg, gotFree model.User
			a.DB.First(&gotBig, big.ID)
			a.DB.First(&gotNeg, neg.ID)
			a.DB.First(&gotFree, free.ID)
			if gotBig.U != 1<<60+3 || gotBig.D != math.MaxInt64 {
				t.Errorf("big: %d/%d", gotBig.U, gotBig.D)
			}
			if gotNeg.U != math.MaxInt64 {
				t.Errorf("negative counter: %d", gotNeg.U)
			}
			if gotFree.U != freeBefore.U || gotFree.D != freeBefore.D {
				t.Errorf("rate 0: %d/%d", gotFree.U, gotFree.D)
			}
			var ids []uint64
			a.DB.Model(&model.StatUser{}).Where("node_id = ?", 9).Order("user_id").Pluck("user_id", &ids)
			if len(ids) != 3 || ids[0] != big.ID || ids[1] != neg.ID || ids[2] != free.ID {
				t.Errorf("stat_users of node 9: %v", ids)
			}
		})
	}
}
