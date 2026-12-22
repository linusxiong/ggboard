package db_test

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/config"
	"github.com/linusxiong/ggboard/internal/db"
	"github.com/linusxiong/ggboard/internal/model"
	"github.com/linusxiong/ggboard/internal/testutil"
)

func TestCreateBatched(t *testing.T) {
	a := testutil.NewTestApp(t)
	statements, params := 0, 0
	if err := a.DB.Callback().Create().After("gorm:create").Register("test:count", func(tx *gorm.DB) {
		if strings.HasPrefix(tx.Statement.SQL.String(), "INSERT") {
			statements++
			params = max(params, len(tx.Statement.Vars))
		}
	}); err != nil {
		t.Fatal(err)
	}
	rows := make([]model.StatNode, 1001)
	for i := range rows {
		rows[i] = model.StatNode{NodeID: uint64(i + 1), U: int64(i)}
	}
	if err := db.CreateBatched(a.DB, &rows).Error; err != nil {
		t.Fatal(err)
	}
	var n int64
	a.DB.Model(&model.StatNode{}).Count(&n)
	if n != 1001 || rows[0].ID == 0 || rows[1000].ID == 0 {
		t.Fatalf("%d rows, ids %d..%d", n, rows[0].ID, rows[1000].ID)
	}
	if statements < 2 || params > 700 {
		t.Fatalf("%d statements with up to %d parameters", statements, params)
	}
	if n := db.BatchRows(a.DB, 10_000); n != 1 {
		t.Fatalf("a row wider than the limit: %d rows per statement", n)
	}
	if a.DBDriver() != config.DriverSQLite {
		t.Fatal("this test is about SQLite")
	}
}
