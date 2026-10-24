package mail

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strconv"

	"github.com/vanicms/vanicms/core/features/settings"
)

// Settings are the owner's mail server settings. The password is kept encrypted in the settings table.
type Settings struct {
	Host      string
	Port      int
	Security  string // none, starttls or tls
	User      string
	Password  string
	FromName  string
	FromEmail string
}

// Configured reports whether there is enough to send mail: a server, a port and a sender address.
func (st Settings) Configured() bool {
	return st.Host != "" && st.Port > 0 && st.FromEmail != ""
}

// Settings reads the mail settings and decrypts the password.
func (s *Service) Settings(ctx context.Context) Settings {
	get := func(key string) string { return settings.Get(ctx, s.DB, "core", key, "") }
	port, _ := strconv.Atoi(get("smtp_port"))
	st := Settings{Host: get("smtp_host"), Port: port, Security: get("smtp_security"), User: get("smtp_user"),
		FromName: get("smtp_from_name"), FromEmail: get("smtp_from_email")}
	if st.Security == "" {
		st.Security = "starttls"
	}
	if enc := get("smtp_password"); enc != "" {
		if pw, err := s.open(enc); err == nil {
			st.Password = pw
		}
	}
	return st
}

// Save stores the settings. An empty password keeps the password that is already stored.
func (s *Service) Save(ctx context.Context, st Settings) error {
	set := func(key, value string) error { return settings.Set(ctx, s.DB, "core", key, value) }
	pairs := [][2]string{{"smtp_host", st.Host}, {"smtp_port", strconv.Itoa(st.Port)}, {"smtp_security", st.Security},
		{"smtp_user", st.User}, {"smtp_from_name", st.FromName}, {"smtp_from_email", st.FromEmail}}
	for _, p := range pairs {
		if err := set(p[0], p[1]); err != nil {
			return err
		}
	}
	if st.Password == "" {
		return nil
	}
	enc, err := s.seal(st.Password)
	if err != nil {
		return err
	}
	return set("smtp_password", enc)
}

// seal encrypts a value with AES-256-GCM. The random nonce is stored in front of the cipher text.
func (s *Service) seal(plain string) (string, error) {
	gcm, err := s.gcm()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

// open reverses seal.
func (s *Service) open(enc string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	gcm, err := s.gcm()
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("mail: stored password is too short")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	return string(plain), err
}

func (s *Service) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(s.key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
