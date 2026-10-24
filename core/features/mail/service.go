// Package mail sends email. The owner enters the mail server in the admin. Messages go to an outbox table first, and a
// worker sends them, with retries. Files: service.go (the service and the queue), settings.go (the settings, with the
// password encrypted), smtp.go (the SMTP conversation), outbox.go (the worker), admin.go (the owner's page).
package mail

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"time"
)

// timeLayout is how times are stored: UTC text, so that SQLite can compare them.
const timeLayout = "2006-01-02 15:04:05"

// Service owns the outbox and the worker that sends from it.
type Service struct {
	DB     *sql.DB
	key    [32]byte // encrypts the mail password; derived from the secret in data/config.json
	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

// New prepares the service. Start runs the worker.
func New(db *sql.DB, secret string) *Service {
	return &Service{DB: db, key: sha256.Sum256([]byte(secret)), wake: make(chan struct{}, 1)}
}

// Enqueue stores a message in the outbox and wakes the worker, which sends it as soon as it can.
func (s *Service) Enqueue(ctx context.Context, to, subject, body string) error {
	now := time.Now().UTC().Format(timeLayout)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO mail_outbox (to_addr, subject, body, next_try_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		to, subject, body, now, now); err != nil {
		return err
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return nil
}
