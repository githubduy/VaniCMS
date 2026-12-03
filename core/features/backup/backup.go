// Package backup exports the whole site (database, uploads, custom themes) as one zip file and restores such a file.
//
// A restore is staged while the server runs (stage.go) and applied by ApplyPending before the database
// is opened on the next start, so a live connection never sees its file replaced. Files that a restore
// replaces are kept in before-restore-<time>/ so they can be put back by hand.
package backup

import (
	"archive/zip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	// FormatVersion is written to manifest.json. A backup with a newer format is refused.
	FormatVersion = 1

	pendingDir = ".restore"
)

type manifest struct {
	App       string    `json:"app"`
	Format    int       `json:"format"`
	Version   string    `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	Note      string    `json:"note"`
}

// Export writes a consistent snapshot of the site to w as a zip archive.
// config.json is left out: it holds the server secret, and a restore creates a new one.
func Export(db *sql.DB, dataDir, version string, w io.Writer) error {
	snap, err := snapshot(db, dataDir)
	if err != nil {
		return err
	}
	defer os.Remove(snap)

	m, err := json.MarshalIndent(manifest{App: "vanicms", Format: FormatVersion, Version: version,
		CreatedAt: time.Now().UTC(), Note: "config.json is not included; a new one is created on restore"}, "", "  ")
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	if err := addBytes(zw, "manifest.json", m); err != nil {
		return err
	}
	if err := addFile(zw, "site.db", snap); err != nil {
		return err
	}
	for _, dir := range []string{"uploads", "themes"} {
		if err := addTree(zw, dataDir, dir); err != nil {
			return err
		}
	}
	return zw.Close()
}

// snapshot copies the database with VACUUM INTO, which is consistent even while the site is in use.
func snapshot(db *sql.DB, dataDir string) (string, error) {
	f, err := os.CreateTemp(dataDir, "snapshot-*.db")
	if err != nil {
		return "", err
	}
	path := f.Name()
	f.Close()
	_ = os.Remove(path) // VACUUM INTO refuses to write over an existing file
	if _, err := db.Exec(`VACUUM INTO ?`, path); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("snapshot: %w", err)
	}
	return path, nil
}

func addBytes(zw *zip.Writer, name string, data []byte) error {
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

func addFile(zw *zip.Writer, name, path string) error {
	src, err := os.Open(path) // #nosec G304 -- path comes from the snapshot temp file or a WalkDir of the data folder, never from a request
	if err != nil {
		return err
	}
	defer src.Close()
	f, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	return err
}

// addTree adds every file under dataDir/dir. A missing folder adds nothing.
func addTree(zw *zip.Writer, dataDir, dir string) error {
	root := filepath.Join(dataDir, dir)
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dataDir, p)
		if err != nil {
			return err
		}
		return addFile(zw, filepath.ToSlash(rel), p)
	})
}

// Pending reports whether a restore is waiting for the next start.
func Pending(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, pendingDir))
	return err == nil
}

// ApplyPending swaps in a staged restore. Call it before the database is opened.
func ApplyPending(dataDir string) error {
	if !Pending(dataDir) {
		return nil
	}
	pending := filepath.Join(dataDir, pendingDir)
	keep := filepath.Join(dataDir, "before-restore-"+time.Now().Format("20060102-150405"))
	if err := os.MkdirAll(keep, 0o750); err != nil {
		return err
	}
	// Move what is replaced out of the way first, so nothing is lost if a later step fails.
	for _, name := range []string{"site.db", "site.db-wal", "site.db-shm", "uploads", "themes"} {
		if err := move(filepath.Join(dataDir, name), filepath.Join(keep, name)); err != nil {
			return err
		}
	}
	// A WAL or SHM file left by the staging check belongs to the staged database; never let it follow the new file.
	for _, name := range []string{"site.db-wal", "site.db-shm"} {
		_ = os.Remove(filepath.Join(pending, name))
	}
	for _, name := range []string{"site.db", "uploads", "themes"} {
		if err := move(filepath.Join(pending, name), filepath.Join(dataDir, name)); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "uploads"), 0o750); err != nil {
		return err
	}
	return os.RemoveAll(pending)
}

// move renames src to dst; a missing src is not an error.
func move(src, dst string) error {
	if _, err := os.Stat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return os.Rename(src, dst)
}
