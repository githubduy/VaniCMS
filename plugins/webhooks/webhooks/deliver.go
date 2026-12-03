package webhooks

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"syscall"
	"time"
)

const (
	// maxRetries is how many times a failed delivery is tried again. The first try is not counted.
	maxRetries = 6
	// batchSize is how many due deliveries one pass takes.
	batchSize = 50
	// workers is how many requests run at once, so one slow address does not hold up the others.
	workers = 4
	// retention is how long finished deliveries are kept for the owner's history.
	retention = 30 * 24 * time.Hour
	// maxBodyRead bounds how much of an answer is read and thrown away.
	maxBodyRead = 64 << 10
)

// requestTimeout bounds one try: connecting, sending and waiting for the answer.
var requestTimeout = 10 * time.Second

// retryWait is the wait before each retry: it grows with every failed try.
var retryWait = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute}

// backoff is the wait after the given number of failed tries.
func backoff(failed int) time.Duration {
	return retryWait[min(max(failed-1, 0), len(retryWait)-1)]
}

// guardedClient sends to public addresses only. The check runs on the address the connection really goes to, after the
// name is resolved, so a name that points at a private address is refused too. Redirects are not followed.
var guardedClient = &http.Client{
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: requestTimeout, Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip != nil && isPrivate(ip) {
				return errPrivateURL
			}
			return nil
		}}).DialContext,
		TLSHandshakeTimeout: requestTimeout,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (s *Service) client() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return guardedClient
}

// Signature is the value of X-Vani-Signature: "sha256=" and the hex HMAC-SHA256 of timestamp, a dot and the body, made with
// the address's secret. A receiver computes the same value and compares it in constant time.
func Signature(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// due is one queued delivery that may be sent now.
type due struct {
	id         int64
	deliveryID string
	event      string
	body       string
	attempts   int
	url        string
	sealed     string
}

// Work sends the queued deliveries until ctx ends. It runs in its own goroutine; nothing waits for it.
func (s *Service) Work(ctx context.Context) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var pruneAt time.Time
	for {
		if _, err := s.RunDue(ctx); err != nil {
			log.Printf("webhooks: queue not read: %v", err)
		}
		if s.now().After(pruneAt) {
			if err := s.prune(ctx); err != nil {
				log.Printf("webhooks: history not cleaned: %v", err)
			}
			pruneAt = s.now().Add(time.Hour)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.wake:
		}
	}
}

// RunDue makes one pass over the queue: every delivery that is due gets one try. It returns how many it tried. Passes
// do not overlap.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	s.run.Lock()
	defer s.run.Unlock()
	now := s.now()
	items, err := s.dueDeliveries(ctx, now)
	if err != nil {
		return 0, err
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, d := range items {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			s.attempt(ctx, d, now)
		}()
	}
	wg.Wait()
	return len(items), nil
}

// dueDeliveries reads the deliveries that may be sent now. The rows are read in full before any request starts, because the
// database has one connection.
func (s *Service) dueDeliveries(ctx context.Context, now time.Time) ([]due, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.delivery_id, d.event, d.body, d.attempts, e.url, e.secret
		FROM webhooks_deliveries d JOIN webhooks_endpoints e ON e.id = d.endpoint_id
		WHERE d.status = 'pending' AND e.active = 1 AND d.next_at <= ?
		ORDER BY d.next_at, d.id LIMIT ?`, stamp(now), batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.id, &d.deliveryID, &d.event, &d.body, &d.attempts, &d.url, &d.sealed); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// attempt sends one try and records the result. A 2xx answer ends the delivery. A failure waits, then tries again, until the
// last retry is used up.
func (s *Service) attempt(ctx context.Context, d due, now time.Time) {
	code, err := s.post(ctx, d, now)
	attempts := d.attempts + 1
	status := "pending"
	switch {
	case err == nil && code >= 200 && code < 300:
		status = "delivered"
	case attempts > maxRetries:
		status = "failed"
		log.Printf("webhooks: %s to %s gave up after %d tries", d.event, d.url, attempts)
	}
	lastErr := ""
	if err != nil {
		lastErr = clip(err.Error())
	}
	next := stamp(now.Add(backoff(attempts)))
	if _, err := s.DB.ExecContext(ctx, `UPDATE webhooks_deliveries
		SET status = ?, attempts = ?, last_code = ?, last_error = ?, next_at = ? WHERE id = ?`,
		status, attempts, code, lastErr, next, d.id); err != nil {
		log.Printf("webhooks: delivery %s not saved: %v", d.deliveryID, err)
	}
}

// post sends the body of one delivery once. It returns the HTTP status, or 0 when no answer came.
func (s *Service) post(ctx context.Context, d due, now time.Time) (int, error) {
	secret, err := open(s.Key, d.sealed)
	if err != nil {
		return 0, err
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url, bytes.NewReader([]byte(d.body)))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "VaniCMS-Webhooks")
	req.Header.Set("X-Vani-Event", d.event)
	req.Header.Set("X-Vani-Delivery", d.deliveryID)
	req.Header.Set("X-Vani-Timestamp", ts)
	req.Header.Set("X-Vani-Signature", Signature(secret, ts, []byte(d.body)))
	res, err := s.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxBodyRead))
	return res.StatusCode, nil
}

// prune deletes finished deliveries older than the retention.
func (s *Service) prune(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM webhooks_deliveries WHERE status <> 'pending' AND created_at < ?`,
		stamp(s.now().Add(-retention)))
	return err
}

// clip shortens an error text for the history.
func clip(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
