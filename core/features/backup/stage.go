package backup

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vanicms/vanicms/core/shared/sqlitex"
)

const (
	stagingDir = ".restore-staging"
	maxFile    = 200 << 20 // one file in a backup
	maxTotal   = 4 << 30   // the whole backup, uncompressed
)

// Stage checks a backup zip and stages it for the next start. The live site does not change.
func Stage(zipPath, dataDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return errors.New("the file is not a zip archive")
	}
	defer zr.Close()

	staging := filepath.Join(dataDir, stagingDir)
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}
	var total uint64
	got := map[string]bool{}
	for _, f := range zr.File {
		if !allowed(f.Name) {
			return fmt.Errorf("unexpected entry %q in the backup", f.Name)
		}
		total += f.UncompressedSize64
		if total > maxTotal {
			return errors.New("the backup is too large")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		got[f.Name] = true
		if err := extract(f, filepath.Join(staging, filepath.FromSlash(f.Name))); err != nil {
			return err
		}
	}
	if !got["manifest.json"] || !got["site.db"] {
		return errors.New("the backup has no manifest.json or site.db")
	}
	if err := checkManifest(filepath.Join(staging, "manifest.json")); err != nil {
		return err
	}
	if err := checkDB(filepath.Join(staging, "site.db")); err != nil {
		return err
	}
	pending := filepath.Join(dataDir, pendingDir)
	if err := os.RemoveAll(pending); err != nil {
		return err
	}
	return os.Rename(staging, pending)
}

// allowed accepts only the known top-level entries and rejects any path that could leave the data folder.
func allowed(name string) bool {
	if strings.ContainsAny(name, "\\:") || strings.HasPrefix(name, "/") {
		return false
	}
	parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	switch parts[0] {
	case "manifest.json", "site.db":
		return len(parts) == 1
	case "uploads", "themes":
		return true
	}
	return false
}

func extract(f *zip.File, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(rc, maxFile+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxFile {
		return errors.New("a file in the backup is too large")
	}
	return nil
}

func checkManifest(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil || m.App != "vanicms" {
		return errors.New("manifest.json is not a VaniCMS manifest")
	}
	if m.Format < 1 || m.Format > FormatVersion {
		return fmt.Errorf("backup format %d is not supported by this version", m.Format)
	}
	return nil
}

// checkDB opens the staged database and confirms it is intact and is a VaniCMS database.
func checkDB(path string) error {
	db, err := sqlitex.Open(path)
	if err != nil {
		return errors.New("the database cannot be read")
	}
	defer db.Close()
	var res string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		return errors.New("the database failed the integrity check")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE owner = 'core'`).Scan(&n); err != nil || n == 0 {
		return errors.New("the database is not a VaniCMS database")
	}
	return nil
}
