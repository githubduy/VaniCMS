// Package sqlitex opens the single VaniCMS SQLite file and applies migrations per owner (core or plugin).
package sqlitex

import (
	"database/sql"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

// Open opens path in WAL mode. Writes are serialised through one connection by the caller's pool limit.
func Open(path string) (*sql.DB, error) {
	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

const bootstrap = `CREATE TABLE IF NOT EXISTS schema_migrations (
	owner TEXT NOT NULL,
	name TEXT NOT NULL,
	applied_at TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (owner, name)
)`

// Migrate applies every *.sql file in dir (sorted by name) that owner has not applied yet.
// Each file runs in its own transaction. Returns the names applied in this call.
func Migrate(db *sql.DB, owner string, files fs.FS, dir string) ([]string, error) {
	if _, err := db.Exec(bootstrap); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	bodies := map[string]string{}
	for _, name := range names {
		body, err := fs.ReadFile(files, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		bodies[name] = string(body)
	}
	return MigrateMap(db, owner, bodies)
}

// MigrateMap applies migrations given as name → SQL (used for plugin migrations sent in the handshake).
func MigrateMap(db *sql.DB, owner string, bodies map[string]string) ([]string, error) {
	if _, err := db.Exec(bootstrap); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(bodies))
	for n := range bodies {
		names = append(names, n)
	}
	sort.Strings(names)
	var applied []string
	for _, name := range names {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE owner = ? AND name = ?`, owner, name).Scan(&n); err != nil {
			return applied, err
		}
		if n > 0 {
			continue
		}
		if err := apply(db, owner, name, bodies[name]); err != nil {
			return applied, fmt.Errorf("migration %s/%s: %w", owner, name, err)
		}
		applied = append(applied, name)
	}
	return applied, nil
}

func apply(db *sql.DB, owner, name, body string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(body); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (owner, name) VALUES (?, ?)`, owner, name); err != nil {
		return err
	}
	return tx.Commit()
}
