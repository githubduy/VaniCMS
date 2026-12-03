package pay

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	enc, err := seal(testKey, "sk_live_secret")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, sealPrefix) || strings.Contains(enc, "sk_live") {
		t.Fatalf("stored value is not sealed: %q", enc)
	}
	plain, err := open(testKey, enc)
	if err != nil || plain != "sk_live_secret" {
		t.Fatalf("open = %q, %v", plain, err)
	}
}

// Two seals of the same secret differ, so equal secrets do not show up as equal values in the database.
func TestSealUsesFreshNonce(t *testing.T) {
	a, _ := seal(testKey, "same")
	b, _ := seal(testKey, "same")
	if a == b {
		t.Fatal("equal ciphertexts for the same secret")
	}
}

func TestOpenWithWrongKeyFails(t *testing.T) {
	enc, _ := seal(testKey, "secret")
	other := bytes.Repeat([]byte{9}, 32)
	if _, err := open(other, enc); err == nil {
		t.Fatal("a secret opened with another key")
	}
}

// A value saved before encryption is read as it is, and the next save encrypts it.
func TestOpenLegacyPlaintext(t *testing.T) {
	plain, err := open(testKey, "sk_test_old")
	if err != nil || plain != "sk_test_old" {
		t.Fatalf("open legacy = %q, %v", plain, err)
	}
}

// The key is created once, with owner-only permissions, and read back on the next start.
func TestLoadKeyCreatesAndReuses(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VANI_DB", filepath.Join(dir, "site.db"))
	k1, err := LoadKey()
	if err != nil || len(k1) != 32 {
		t.Fatalf("first LoadKey = %d bytes, %v", len(k1), err)
	}
	info, err := os.Stat(filepath.Join(dir, keyFile))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %v, want 0600", info.Mode().Perm())
	}
	k2, err := LoadKey()
	if err != nil || !bytes.Equal(k1, k2) {
		t.Fatal("second LoadKey returned a different key")
	}
}

func TestLoadKeyDamagedFileRefused(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VANI_DB", filepath.Join(dir, "site.db"))
	if err := os.WriteFile(filepath.Join(dir, keyFile), []byte("not hex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadKey(); err == nil {
		t.Fatal("a damaged key file was accepted")
	}
}

// Saved secrets are encrypted in the database and read back by LoadConfig with the same key.
func TestSecretsStoredEncrypted(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE settings (owner TEXT NOT NULL DEFAULT 'core', key TEXT NOT NULL, value TEXT NOT NULL,
		PRIMARY KEY (owner, key))`); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	in := Config{PayPalID: "client", PayPalSecret: "paypal-secret-value", StripeKey: "sk_test_abc", PayPalHook: "WH-1"}
	if err := SaveConfig(ctx, db, testKey, in); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := db.QueryRow(`SELECT value FROM settings WHERE owner = 'payments' AND key = 'paypal_secret'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "paypal-secret-value") {
		t.Fatal("the PayPal secret is stored in plain text")
	}
	out, err := LoadConfig(ctx, db, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if out.PayPalSecret != "paypal-secret-value" || out.StripeKey != "sk_test_abc" || out.PayPalHook != "WH-1" {
		t.Fatalf("loaded config = %+v", out)
	}
}
