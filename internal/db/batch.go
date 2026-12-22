package db

import (
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/config"
)

const (
	// sqliteBatchParams is about how many parameters a bulk statement carries on SQLite. The driver finds each
	// parameter's value with a linear search, so binding n of them costs n²/2 steps: with 500 rows of users in one
	// statement (18,000 parameters) a row costs 7 times what it costs with 16. Between 300 and 1,000 parameters the
	// cost per row is flat: compiling more statements and binding longer ones even out (docs/perf/README.md).
	sqliteBatchParams = 600
	// serverBatchRows is the batch for PostgreSQL and MySQL: every statement is a round trip, binding is linear, and
	// 500 rows of the widest table stay below their 65,535 parameters.
	serverBatchRows = 500
)

// BatchRows returns how many rows one bulk statement (multi-row INSERT, UPDATE … FROM VALUES) should carry on d's
// database when a row binds columns parameters.
func BatchRows(d *gorm.DB, columns int) int {
	if d.Dialector.Name() != config.DriverSQLite {
		return serverBatchRows
	}
	return max(1, sqliteBatchParams/max(1, columns))
}

// CreateBatched is CreateInBatches with BatchRows rows of the model T per statement.
func CreateBatched[T any](tx *gorm.DB, rows *[]T) *gorm.DB {
	columns := 1
	stmt := &gorm.Statement{DB: tx}
	if err := stmt.Parse(new(T)); err == nil { // Create reports the error
		columns = len(stmt.Schema.DBNames)
	}
	return tx.CreateInBatches(rows, BatchRows(tx, columns))
}
