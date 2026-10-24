// Package media: upload API (multipart, many files), de-duplication by SHA-256, file storage under data/uploads.
// Image work is done by shared/imagex; this package only stores and lists.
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
	"path/filepath"
	"strconv"
	"time"

	"github.com/vanicms/vanicms/core/shared/imagex"
)

// Item is what the API returns for one media file.
type Item struct {
	ID           int64  `json:"id"`
	URL          string `json:"url"`
	Thumb        string `json:"thumb"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Bytes        int    `json:"bytes"`
	Medium       string `json:"medium"`      // the 800 px copy, when there is one
	MediumWidth  int    `json:"mediumWidth"` // size of Medium
	MediumHeight int    `json:"mediumHeight"`
	Dup          bool   `json:"duplicate,omitempty"`
	Ms           int64  `json:"ms"` // processing time, shown in admin and checked by tests
}

// Service stores media in DataDir/uploads and the media table.
type Service struct {
	DB      *sql.DB
	DataDir string
}

// Register adds the API and the public /uploads/ file server.
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("POST /admin/api/media", s.upload)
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
		it, err := s.Store(data)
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

// Store processes and saves one upload, or returns the existing item for identical bytes.
func (s *Service) Store(data []byte) (Item, error) {
	start := time.Now()
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	if it, err := s.byHash(hash); err == nil {
		it.Dup = true
		return it, nil
	}
	vs, err := imagex.Process(data)
	if err != nil {
		return Item{}, err
	}
	dir := filepath.Join("uploads", time.Now().Format("2006"), time.Now().Format("01"))
	if err := os.MkdirAll(filepath.Join(s.DataDir, dir), 0o755); err != nil {
		return Item{}, err
	}
	name := randomName()
	paths := map[string]string{}
	for _, v := range vs {
		file := name + ".jpg"
		if v.Side > 0 {
			file = name + "-" + strconv.Itoa(v.Side) + ".jpg"
		}
		rel := filepath.ToSlash(filepath.Join(dir, file))
		if err := os.WriteFile(filepath.Join(s.DataDir, rel), v.Data, 0o644); err != nil {
			return Item{}, err
		}
		paths[strconv.Itoa(v.Side)] = rel
	}
	variants, _ := json.Marshal(paths)
	mainV := vs[0]
	res, err := s.DB.Exec(`INSERT INTO media (path, sha256, width, height, bytes, variants) VALUES (?, ?, ?, ?, ?, ?)`,
		paths["0"], hash, mainV.Width, mainV.Height, len(mainV.Data), string(variants))
	if err != nil {
		return Item{}, err
	}
	id, _ := res.LastInsertId()
	it := item(id, paths["0"], string(variants), mainV.Width, mainV.Height, len(mainV.Data))
	it.Ms = time.Since(start).Milliseconds()
	return it, nil
}

func (s *Service) byHash(hash string) (Item, error) {
	var id int64
	var path, variants string
	var w, h, n int
	err := s.DB.QueryRow(`SELECT id, path, variants, width, height, bytes FROM media WHERE sha256 = ? AND deleted_at IS NULL LIMIT 1`, hash).
		Scan(&id, &path, &variants, &w, &h, &n)
	if err != nil {
		return Item{}, err
	}
	return item(id, path, variants, w, h, n), nil
}

// Find returns one photo, unless it was deleted.
func Find(ctx context.Context, db *sql.DB, id int64) (Item, bool) {
	var path, variants string
	var w, h, n int
	err := db.QueryRowContext(ctx, `SELECT path, variants, width, height, bytes FROM media WHERE id = ? AND deleted_at IS NULL`, id).
		Scan(&path, &variants, &w, &h, &n)
	return item(id, path, variants, w, h, n), err == nil
}

// List returns the newest photos that were not deleted, for the pickers in the editors.
func List(ctx context.Context, db *sql.DB, limit int) ([]Item, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, path, variants, width, height, bytes FROM media WHERE deleted_at IS NULL ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var id int64
		var path, variants string
		var w, h, n int
		if err := rows.Scan(&id, &path, &variants, &w, &h, &n); err != nil {
			return nil, err
		}
		out = append(out, item(id, path, variants, w, h, n))
	}
	return out, rows.Err()
}

// item is the API view of a stored photo. The 800 px copy has the size that imagex gives it.
func item(id int64, path, variants string, w, h, n int) Item {
	var v map[string]string
	_ = json.Unmarshal([]byte(variants), &v)
	thumb := path
	if t := v["400"]; t != "" {
		thumb = t
	}
	it := Item{ID: id, URL: "/" + path, Thumb: "/" + thumb, Width: w, Height: h, Bytes: n}
	if m := v["800"]; m != "" {
		it.Medium = "/" + m
		it.MediumWidth, it.MediumHeight = imagex.FitDims(w, h, 800)
	}
	return it
}

func randomName() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
