package sdk

import (
	"database/sql"
	"errors"
	"os"

	_ "modernc.org/sqlite"
)

// OpenDB opens the site database the core gave this plugin (same file, WAL, shared with the core).
// Write only tables prefixed with your plugin id, plus append-only shared tables (audit_log, media_usage).
func OpenDB() (*sql.DB, error) {
	path := os.Getenv(EnvDB)
	if path == "" {
		return nil, errors.New(EnvDB + " not set")
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, db.Ping()
}
