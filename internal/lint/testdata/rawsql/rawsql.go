package rawsql

import (
	"context"
	"database/sql"
	"strings"

	"gorm.io/gorm"
)

const users = "users"

func quoteName(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func count(ctx context.Context, tx *gorm.DB, std *sql.DB, table string) {
	tx.Raw("SELECT COUNT(*) FROM " + table) // want rawsql
	q := "TRUNCATE " + table                // want rawsql
	tx.Exec(q)
	_, _ = std.ExecContext(ctx, "DROP TABLE "+table) // want rawsql

	tx.Raw("SELECT COUNT(*) FROM "+users+" WHERE id = ?", 1)
	tx.Raw("SELECT COUNT(*) FROM " + quoteName(table))
	name := quoteName(table)
	tx.Raw("SELECT COUNT(*) FROM "+name+" WHERE name = ?", "a"+table)
}
