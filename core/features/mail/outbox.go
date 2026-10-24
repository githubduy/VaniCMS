package mail

import (
	"context"
	"log"
	"time"
)

const (
	maxAttempts = 5  // a message that fails this many times is marked failed
	batchSize   = 10 // messages sent in one round
)

// Start runs the worker until Close. It sends the queued messages when woken, and at least every two seconds.
func (s *Service) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done = cancel, make(chan struct{})
	go func() {
		defer close(s.done)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			case <-ticker.C:
			}
			s.sendDue(ctx)
		}
	}()
}

// Close stops the worker and waits for the send it is doing.
func (s *Service) Close() {
	if s.cancel != nil {
		s.cancel()
		<-s.done
	}
}

// due is one queued message.
type due struct {
	ID       int64
	To       string
	Subject  string
	Body     string
	Attempts int
}

// sendDue sends the queued messages that are due now.
func (s *Service) sendDue(ctx context.Context) {
	now := time.Now().UTC().Format(timeLayout)
	rows, err := s.DB.QueryContext(ctx, `SELECT id, to_addr, subject, body, attempts FROM mail_outbox
		WHERE status = 'queued' AND next_try_at <= ? ORDER BY id LIMIT ?`, now, batchSize)
	if err != nil {
		log.Printf("mail: outbox: %v", err)
		return
	}
	var list []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.ID, &d.To, &d.Subject, &d.Body, &d.Attempts); err != nil {
			log.Printf("mail: outbox: %v", err)
			break
		}
		list = append(list, d)
	}
	rows.Close()
	for _, d := range list {
		err := errNotConfigured
		if st := s.Settings(ctx); st.Configured() {
			err = send(st, d.To, d.Subject, d.Body)
		}
		s.record(ctx, d.ID, d.Attempts+1, err)
	}
}

// record stores the outcome of one attempt: sent, retried later, or failed for good.
func (s *Service) record(ctx context.Context, id int64, attempts int, err error) {
	now := time.Now().UTC()
	switch {
	case err == nil:
		_, _ = s.DB.ExecContext(ctx, `UPDATE mail_outbox SET status = 'sent', attempts = ?, last_error = '', sent_at = ? WHERE id = ?`,
			attempts, now.Format(timeLayout), id)
	case attempts >= maxAttempts:
		_, _ = s.DB.ExecContext(ctx, `UPDATE mail_outbox SET status = 'failed', attempts = ?, last_error = ? WHERE id = ?`,
			attempts, err.Error(), id)
	default:
		next := now.Add(time.Duration(attempts) * time.Minute)
		_, _ = s.DB.ExecContext(ctx, `UPDATE mail_outbox SET attempts = ?, last_error = ?, next_try_at = ? WHERE id = ?`,
			attempts, err.Error(), next.Format(timeLayout), id)
	}
}
