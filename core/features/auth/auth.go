// Package auth: password hashing (pbkdf2-sha256) and cookie sessions stored as token hashes.
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vanicms/vanicms/core/shared/httpx"
)

const (
	iterations = 210_000
	CookieName = "vani_session"
	sessionTTL = 30 * 24 * time.Hour
)

var b64 = base64.RawStdEncoding

// HashPassword returns "pbkdf2-sha256$iter$salt$hash".
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, pw, salt, iterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterations, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// CheckPassword compares pw with a stored hash in constant time.
func CheckPassword(stored, pw string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err1 := strconv.Atoi(parts[1])
	salt, err2 := b64.DecodeString(parts[2])
	want, err3 := b64.DecodeString(parts[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// WeakPassword returns a reason if pw is too weak, or "".
func WeakPassword(pw string) string {
	if len([]rune(pw)) < 10 {
		return "setup.error.weak"
	}
	return ""
}

// StartSession stores a new session for userID and sets the cookie.
func StartSession(w http.ResponseWriter, r *http.Request, db *sql.DB, userID int64) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := hex.EncodeToString(raw)
	exp := time.Now().Add(sessionTTL).UTC()
	if _, err := db.Exec(`INSERT INTO sessions (id_hash, user_id, expires_at) VALUES (?, ?, ?)`,
		hashToken(token), userID, exp.Format(time.RFC3339)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: token, Path: "/", Expires: exp,
		HttpOnly: true, Secure: httpx.IsHTTPS(r), SameSite: http.SameSiteLaxMode})
	return nil
}

// UserID returns the logged-in user id, or 0.
func UserID(r *http.Request, db *sql.DB) int64 {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return 0
	}
	var id int64
	err = db.QueryRowContext(r.Context(), `SELECT s.user_id FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.id_hash = ? AND s.expires_at > ? AND u.disabled = 0`,
		hashToken(c.Value), time.Now().UTC().Format(time.RFC3339)).Scan(&id)
	if err != nil {
		return 0
	}
	return id
}

func hashToken(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}
