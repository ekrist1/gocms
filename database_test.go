package gocms_test

import (
	"os"

	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
)

var testDrivers = []db.Driver{sqlite.Driver, postgres.Driver}

// testDatabase is SQLite in memory, unless GOCMS_TEST_DATABASE_URL names a
// PostgreSQL server. The tests create databases of their own there.
func testDatabase() string {
	if url := os.Getenv("GOCMS_TEST_DATABASE_URL"); url != "" {
		return url
	}
	return "sqlite::memory:"
}
