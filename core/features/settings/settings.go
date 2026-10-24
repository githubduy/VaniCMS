// Package settings reads and writes key-value settings grouped by owner (core or a plugin id).
package settings

import (
	"context"
	"database/sql"
)

// Get returns the value or def when unset.
func Get(ctx context.Context, db *sql.DB, owner, key, def string) string {
	var v string
	if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE owner = ? AND key = ?`, owner, key).Scan(&v); err != nil {
		return def
	}
	return v
}

// Set upserts a value.
func Set(ctx context.Context, db *sql.DB, owner, key, value string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO settings (owner, key, value) VALUES (?, ?, ?)
		ON CONFLICT(owner, key) DO UPDATE SET value = excluded.value`, owner, key, value)
	return err
}
