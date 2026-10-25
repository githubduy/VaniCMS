// Package config loads data/config.json, creating it with safe defaults on first run.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config is the on-disk configuration stored next to the database.
type Config struct {
	Port   int    `json:"port"`
	Secret string `json:"secret"` // signs sessions and plugin tokens; never leaves data/
	// AllowLocalFetch lets the photo library fetch images from private and loopback addresses. Off by default.
	AllowLocalFetch bool `json:"allow_local_fetch,omitempty"`
}

const fileName = "config.json"

// Load reads dataDir/config.json, or writes a fresh one if it does not exist.
func Load(dataDir string) (Config, error) {
	path := filepath.Join(dataDir, fileName)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := Config{Port: 8080, Secret: randomHex(32)}
		return c, save(path, c)
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return Config{}, err
	}
	if c.Secret == "" {
		c.Secret = randomHex(32)
		if err := save(path, c); err != nil {
			return Config{}, err
		}
	}
	return c, nil
}

func save(path string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
