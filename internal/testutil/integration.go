//go:build integration

package testutil

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	mysqldriver "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/linusxiong/ggboard/internal/config"
)

// OnServer puts the test app on its own database of the PostgreSQL or MySQL server named by
// GGBOARD_IT_POSTGRES_DSN / GGBOARD_IT_MYSQL_DSN (see internal/importer/xboard/integration_test.go) and drops the
// database afterwards. The test is skipped when the variable is not set.
func OnServer(t testing.TB, driver string) Option {
	t.Helper()
	env := map[string]string{config.DriverPostgres: "GGBOARD_IT_POSTGRES_DSN", config.DriverMySQL: "GGBOARD_IT_MYSQL_DSN"}[driver]
	admin := os.Getenv(env)
	if admin == "" {
		t.Skip(env + " not set")
	}
	conn, err := sql.Open(map[string]string{config.DriverPostgres: "pgx", config.DriverMySQL: "mysql"}[driver], admin)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "ggb_it_" + hex.EncodeToString(b)
	create, drop := "CREATE DATABASE "+name, "DROP DATABASE IF EXISTS "+name
	if driver == config.DriverMySQL {
		create += " CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"
	} else {
		drop += " WITH (FORCE)"
	}
	if _, err := conn.Exec(create); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = conn.Exec(drop); _ = conn.Close() })
	var dsn string
	if driver == config.DriverPostgres {
		u, err := url.Parse(admin)
		if err != nil {
			t.Fatal(err)
		}
		u.Path = "/" + name
		dsn = u.String()
	} else {
		cfg, err := mysqldriver.ParseDSN(admin)
		if err != nil {
			t.Fatal(err)
		}
		cfg.DBName = name
		dsn = cfg.FormatDSN()
	}
	return WithConfig(func(c *config.Config) { c.Database = config.DatabaseConfig{Driver: driver, DSN: dsn} })
}
