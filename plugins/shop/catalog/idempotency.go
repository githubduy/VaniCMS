package catalog

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// Idempotency of the API writes. A POST or PATCH carries an Idempotency-Key header. The first request with a key runs
// and its answer is kept for 24 hours. A request with the same key, the same method, path and body gets that answer
// again and runs nothing. The same key with another request is refused with 422.
//
// The key is checked, the write made and the answer kept in one transaction, so a crash leaves neither half. The pool
// of the plugin has one connection, so two requests with the same key cannot both pass the check. A refusal (4xx)
// writes nothing: its transaction is dropped, and only the refusal is kept, so a retry with the same key gets the same
// refusal. Use a new key to try again after a refusal.

const (
	headerIdempotencyKey = "Idempotency-Key"
	headerReplayed       = "Idempotent-Replayed"
	idempotencyTTL       = 24 * time.Hour
	maxIdempotencyKey    = 255
)

// apiNow is the clock of the key expiry; tests replace it.
var apiNow = time.Now

// fingerprint identifies a request for the key check: its method, path and body.
func fingerprint(method, path string, body []byte) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s %s\n", method, path)
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// idempotent runs a write under its Idempotency-Key. run receives the transaction and the request body; it returns the
// answer, and the work it did takes effect only when the answer is a success or a refusal the client should see again.
// A Go error (a database failure) is answered with 500 and nothing is kept.
func (s *Shop) idempotent(w http.ResponseWriter, r *http.Request, run func(ctx context.Context, tx *sql.Tx, body []byte) (apiResult, error)) {
	key := r.Header.Get(headerIdempotencyKey)
	switch {
	case key == "":
		writeResult(w, failure(http.StatusBadRequest, "idempotency_key_required", "this request needs an Idempotency-Key header"))
		return
	case len(key) > maxIdempotencyKey:
		writeResult(w, failure(http.StatusBadRequest, "idempotency_key_too_long", "an Idempotency-Key is at most 255 bytes"))
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, apiBodyLimit+1))
	if err != nil {
		writeResult(w, failure(http.StatusBadRequest, "invalid_body", "the request body could not be read"))
		return
	}
	if len(body) > apiBodyLimit {
		writeResult(w, failure(http.StatusRequestEntityTooLarge, "body_too_large", "the request body is larger than 1 MB"))
		return
	}
	ctx := r.Context()
	res, err := s.keep(ctx, sdk.APIToken(r), key, fingerprint(r.Method, r.URL.Path, body), func(tx *sql.Tx) (apiResult, error) {
		return run(ctx, tx, body)
	})
	if err != nil {
		apiFailed(w, r, err)
		return
	}
	if res.replayed {
		w.Header().Set(headerReplayed, "true")
	}
	writeResult(w, res)
}

// keep is the key check, the write and the kept answer in one transaction. See the comment at the top of the file.
func (s *Shop) keep(ctx context.Context, token, key, fp string, run func(tx *sql.Tx) (apiResult, error)) (apiResult, error) {
	now := apiNow().Unix()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return apiResult{}, err
	}
	defer tx.Rollback()
	prevFP, prev, found, err := findKey(ctx, tx, token, key, now)
	if err != nil {
		return apiResult{}, err
	}
	if found {
		if prevFP != fp {
			return failure(http.StatusUnprocessableEntity, "idempotency_key_reused",
				"this Idempotency-Key was used with another request"), nil
		}
		prev.replayed = true
		return prev, nil
	}
	res, err := run(tx)
	if err != nil {
		return apiResult{}, err
	}
	if res.Status >= http.StatusBadRequest {
		// A refusal wrote nothing that counts: drop the transaction, then keep only the answer.
		if err := tx.Rollback(); err != nil {
			return apiResult{}, err
		}
		if err := storeKey(ctx, s.DB, token, key, fp, res, now); err != nil {
			return apiResult{}, err
		}
		return res, nil
	}
	if err := storeKey(ctx, tx, token, key, fp, res, now); err != nil {
		return apiResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return apiResult{}, err
	}
	if res.after != nil {
		res.after()
	}
	return res, nil
}

// findKey reads the answer kept for a key. A key older than 24 hours is removed and counts as unused.
func findKey(ctx context.Context, tx *sql.Tx, token, key string, now int64) (string, apiResult, bool, error) {
	var fp, response string
	var status int
	var created int64
	err := tx.QueryRowContext(ctx, `SELECT fingerprint, status, response, created_at FROM shop_api_idempotency
		WHERE token_id = ? AND idem_key = ?`, token, key).Scan(&fp, &status, &response, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return "", apiResult{}, false, nil
	}
	if err != nil {
		return "", apiResult{}, false, err
	}
	if now-created >= int64(idempotencyTTL/time.Second) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_api_idempotency WHERE token_id = ? AND idem_key = ?`, token, key); err != nil {
			return "", apiResult{}, false, err
		}
		return "", apiResult{}, false, nil
	}
	return fp, apiResult{Status: status, JSON: []byte(response)}, true, nil
}

// execer is what storeKey writes with: the transaction, or the pool for a refusal.
type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// storeKey keeps an answer under its key and removes the keys that expired.
func storeKey(ctx context.Context, q execer, token, key, fp string, res apiResult, now int64) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM shop_api_idempotency WHERE created_at <= ?`, now-int64(idempotencyTTL/time.Second)); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO shop_api_idempotency (token_id, idem_key, fingerprint, status, response, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, token, key, fp, res.Status, string(res.JSON), now)
	return err
}
