// Package media is the photo library: uploads (multipart, many files, de-duplicated by SHA-256) are stored under
// DataDir/uploads. library.go is the admin page, trash.go empties the trash. Image work is done by shared/imagex;
// this package stores, lists and records where photos are used.
package media

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/vanicms/vanicms/core/shared/imagex"
)

// timeLayout is how the database keeps times: UTC, as SQLite writes them.
const timeLayout = "2006-01-02 15:04:05"

// cols lists the columns scan reads, in order.
const cols = "id, path, variants, width, height, bytes, name, alt, focal_x, focal_y"

// workers bounds how many images are decoded and encoded at once: one per CPU.
var workers = make(chan struct{}, runtime.NumCPU())

// Item is what the API returns for one media file, and what the library shows.
type Item struct {
	ID           int64   `json:"id"`
	URL          string  `json:"url"`
	Thumb        string  `json:"thumb"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Bytes        int     `json:"bytes"`
	Medium       string  `json:"medium"`      // the 800 px copy, when there is one
	MediumWidth  int     `json:"mediumWidth"` // size of Medium
	MediumHeight int     `json:"mediumHeight"`
	Name         string  `json:"name"`                 // the file name as uploaded
	Alt          string  `json:"alt"`                  // describes the photo; empty means the alt text is still missing
	FocalX       float64 `json:"focalX"`               // where the subject is, in percent of the width
	FocalY       float64 `json:"focalY"`               // and of the height
	WebP         string  `json:"webp,omitempty"`       // the main copy as WebP, when there is one
	MediumWebP   string  `json:"mediumWebp,omitempty"` // the 800 px copy as WebP
	Dup          bool    `json:"duplicate,omitempty"`
	Ms           int64   `json:"ms"` // processing time, shown in admin and checked by tests
}

// Service stores media in DataDir/uploads and the media table.
type Service struct {
	DB      *sql.DB
	DataDir string
	// AllowLocalFetch lets a photo be fetched from a private or loopback address. The owner sets it in config.json.
	AllowLocalFetch bool
}

// Register adds the upload API, the library page and the public /uploads/ file server.
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("POST /admin/api/media", s.upload)
	m.HandleFunc("GET /admin/media", s.library)
	m.HandleFunc("POST /admin/media/bulk", s.bulk)
	m.HandleFunc("POST /admin/media/{id}/alt", s.setAlt)
	m.HandleFunc("POST /admin/media/{id}/focal", s.setFocal)
	m.HandleFunc("POST /admin/media/{id}/delete", s.remove)
	m.HandleFunc("POST /admin/media/{id}/restore", s.restore)
	m.HandleFunc("POST /admin/media/fetch", s.fetch)
	m.HandleFunc("GET /admin/media/{id}/edit", s.editPage)
	m.HandleFunc("POST /admin/media/{id}/edit", s.edit)
	uploads := http.StripPrefix("/uploads/", http.FileServer(http.Dir(filepath.Join(s.DataDir, "uploads"))))
	m.Handle("GET /uploads/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		uploads.ServeHTTP(w, r)
	}))
}

func (s *Service) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8*imagex.MaxInput)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, "upload too large or malformed", http.StatusRequestEntityTooLarge)
		return
	}
	var out []Item
	for _, fh := range r.MultipartForm.File["file"] {
		f, err := fh.Open()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, imagex.MaxInput+1))
		f.Close()
		if err != nil || len(data) > imagex.MaxInput {
			http.Error(w, fh.Filename+": larger than 15 MB", http.StatusRequestEntityTooLarge)
			return
		}
		it, err := s.Store(fh.Filename, data)
		switch {
		case errors.Is(err, imagex.ErrNotImage), errors.Is(err, imagex.ErrTooLarge):
			http.Error(w, fh.Filename+": "+err.Error(), http.StatusUnsupportedMediaType)
			return
		case err != nil:
			http.Error(w, "could not save image", http.StatusInternalServerError)
			return
		}
		out = append(out, it)
	}
	if len(out) == 0 {
		http.Error(w, "no file", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// Store processes and saves one upload, or returns the existing item for identical bytes. name is the file name the
// visitor chose; the alt text starts as a suggestion made from it.
func (s *Service) Store(name string, data []byte) (Item, error) {
	start := time.Now()
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	if it, err := s.byHash(hash); err == nil {
		it.Dup = true
		return it, nil
	}
	workers <- struct{}{}
	vs, err := imagex.Process(data)
	<-workers
	if err != nil {
		return Item{}, err
	}
	name = cleanName(name)
	it, err := s.save(name, suggestAlt(name), hash, vs)
	if err != nil {
		return Item{}, err
	}
	it.Ms = time.Since(start).Milliseconds()
	return it, nil
}

// save writes the variants of a photo and records it. hash identifies the photo; alt is its first alt text. The
// variants come JPEG first, the main picture before its smaller copies.
func (s *Service) save(name, alt, hash string, vs []imagex.Variant) (Item, error) {
	dir := filepath.Join("uploads", time.Now().Format("2006"), time.Now().Format("01"))
	if err := os.MkdirAll(filepath.Join(s.DataDir, dir), 0o750); err != nil {
		return Item{}, err
	}
	base := randomName()
	paths := map[string]string{}
	for _, v := range vs {
		key, ext := strconv.Itoa(v.Side), ".jpg"
		if v.Format == imagex.WebP {
			key, ext = key+".webp", ".webp"
		}
		file := base + ext
		if v.Side > 0 {
			file = base + "-" + strconv.Itoa(v.Side) + ext
		}
		rel := filepath.ToSlash(filepath.Join(dir, file))
		if err := os.WriteFile(filepath.Join(s.DataDir, rel), v.Data, 0o600); err != nil {
			return Item{}, err
		}
		paths[key] = rel
	}
	variants, _ := json.Marshal(paths)
	mainV := vs[0]
	res, err := s.DB.Exec(`INSERT INTO media (path, sha256, width, height, bytes, variants, name, alt) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		paths["0"], hash, mainV.Width, mainV.Height, len(mainV.Data), string(variants), name, alt)
	if err != nil {
		return Item{}, err
	}
	id, _ := res.LastInsertId()
	it := item(id, paths["0"], string(variants), mainV.Width, mainV.Height, len(mainV.Data))
	it.Name, it.Alt, it.FocalX, it.FocalY = name, alt, 50, 50
	return it, nil
}

func (s *Service) byHash(hash string) (Item, error) {
	return scan(s.DB.QueryRow(`SELECT `+cols+` FROM media WHERE sha256 = ? AND deleted_at IS NULL LIMIT 1`, hash))
}

// Find returns one photo, unless it was deleted.
func Find(ctx context.Context, db *sql.DB, id int64) (Item, bool) {
	it, err := scan(db.QueryRowContext(ctx, `SELECT `+cols+` FROM media WHERE id = ? AND deleted_at IS NULL`, id))
	return it, err == nil
}

// List returns the newest photos that were not deleted, for the pickers in the editors.
func List(ctx context.Context, db *sql.DB, limit int) ([]Item, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+cols+` FROM media WHERE deleted_at IS NULL ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		it, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// rowScanner is what scan reads from: a *sql.Row or a *sql.Rows.
type rowScanner interface{ Scan(dest ...any) error }

// scan reads one row of cols. Extra destinations are read after those columns.
func scan(rs rowScanner, extra ...any) (Item, error) {
	var id int64
	var path, variants, name, alt string
	var w, h, n int
	var fx, fy float64
	dest := append([]any{&id, &path, &variants, &w, &h, &n, &name, &alt, &fx, &fy}, extra...)
	if err := rs.Scan(dest...); err != nil {
		return Item{}, err
	}
	it := item(id, path, variants, w, h, n)
	it.Name, it.Alt, it.FocalX, it.FocalY = name, alt, fx, fy
	return it, nil
}

// item is the view of a stored photo. The 800 px copy has the size that imagex gives it.
func item(id int64, path, variants string, w, h, n int) Item {
	var v map[string]string
	_ = json.Unmarshal([]byte(variants), &v)
	thumb := path
	if t := v["400"]; t != "" {
		thumb = t
	}
	it := Item{ID: id, URL: "/" + path, Thumb: "/" + thumb, Width: w, Height: h, Bytes: n}
	if v["0.webp"] != "" {
		it.WebP = "/" + v["0.webp"]
	}
	if m := v["800"]; m != "" {
		it.Medium = "/" + m
		it.MediumWidth, it.MediumHeight = imagex.FitDims(w, h, 800)
		if v["800.webp"] != "" {
			it.MediumWebP = "/" + v["800.webp"]
		}
	}
	return it
}

// cleanName keeps the base name of an uploaded file, without folders or control characters, up to 120 characters.
func cleanName(name string) string {
	// path, not filepath: after the replacement only "/" separates names, on every system.
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	if name == "." || name == "/" {
		return ""
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > 120 {
		name = string(runes[:120])
	}
	return name
}

// suggestAlt makes a first alt text from a file name: "sunset-beach_01.jpg" becomes "Sunset beach 01".
func suggestAlt(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	text := []rune(strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(base)), " "))
	if len(text) == 0 {
		return ""
	}
	text[0] = unicode.ToUpper(text[0])
	if len(text) > 200 {
		text = text[:200]
	}
	return string(text)
}

// safePath returns where a stored file lives. Only paths under uploads/ are accepted.
func safePath(dataDir, rel string) (string, bool) {
	if !strings.HasPrefix(rel, "uploads/") || strings.Contains(rel, "..") {
		return "", false
	}
	return filepath.Join(dataDir, filepath.FromSlash(rel)), true
}

// stamp is the current time as the database keeps it.
func stamp() string { return time.Now().UTC().Format(timeLayout) }

func randomName() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
