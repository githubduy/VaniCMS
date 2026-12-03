package webhooks

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// The module keeps its own key for the signing secrets. The key is in webhooks.key next to the site database, not in the
// database, so a copy of the database alone does not reveal the secrets. Back the key file up with the database: without
// it, the stored secrets cannot be read and each address needs a new secret.
const (
	keyFile    = "webhooks.key"
	sealPrefix = "enc1:" // marks a secret written with the key
)

// LoadKey reads the module's key, creating it the first time. It is called once, at start.
func LoadKey() ([]byte, error) {
	dbPath := os.Getenv(sdk.EnvDB)
	if dbPath == "" {
		return nil, errors.New(sdk.EnvDB + " not set")
	}
	path := filepath.Join(filepath.Dir(dbPath), keyFile)
	raw, err := os.ReadFile(path)
	if err == nil {
		key, err := hex.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil || len(key) != 32 {
			return nil, errors.New(keyFile + " is damaged; restore it from backup")
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	// O_EXCL: never replace a key that another process may have just written.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.WriteString(hex.EncodeToString(key) + "\n"); err != nil {
		return nil, err
	}
	return key, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("webhooks key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// seal encrypts a secret with AES-256-GCM.
func seal(key []byte, plain string) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return sealPrefix + base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

// open reverses seal.
func open(key []byte, stored string) (string, error) {
	if !strings.HasPrefix(stored, sealPrefix) {
		return "", errors.New("secret is not sealed")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, sealPrefix))
	if err != nil {
		return "", err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("secret is too short")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("secret cannot be read with the webhooks key")
	}
	return string(plain), nil
}
