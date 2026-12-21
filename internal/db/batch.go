package db

import (
	"gorm.io/gorm"

	"github.com/linusxiong/ggboard/internal/config"
)

const (
	// sqliteBatchParams is about how many parameters a bulk statement carries on SQLite. The driver finds each
	// parameter's value with a linear search, so binding n of them costs n²/2 steps: a 500-row insert of 6 columns
	// spends 70 % of its time there. Around 400 parameters that cost equals the cost of compiling the statement,
	// which is the minimum per row (docs/perf/README.md).
	sqliteBatchParams = 400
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
