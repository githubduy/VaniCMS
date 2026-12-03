package webhooks

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/vanicms/vanicms/sdk"
)

func TestSealOpen(t *testing.T) {
	sealed, err := seal(testKey, "whsec_plain_value")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains([]byte(sealed), []byte("whsec_plain_value")) {
		t.Fatal("the sealed value shows the secret")
	}
	got, err := open(testKey, sealed)
	if err != nil || got != "whsec_plain_value" {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := open(bytes.Repeat([]byte{1}, 32), sealed); err == nil {
		t.Fatal("another key opened the secret")
	}
	if _, err := open(testKey, "whsec_plain_value"); err == nil {
		t.Fatal("a value that was never sealed was accepted")
	}
}

func TestLoadKeyCreatesOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(sdk.EnvDB, filepath.Join(dir, "site.db"))
	first, err := LoadKey()
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 || !bytes.Equal(first, second) {
		t.Fatal("the key changed between two starts")
	}
}
