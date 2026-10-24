package backup

import (
	"database/sql"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"time"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/csrf"
	"github.com/vanicms/vanicms/core/web"
)

// maxUpload caps a restore upload; a shop with many photos can have a large backup.
const maxUpload = 4 << 30

// Service serves the backup pages: download and restore for the owner, and restore on a fresh install.
type Service struct {
	DB      *sql.DB
	DataDir string
	Version string
}

// Register adds the routes. The restore uploads are multipart; the CSRF check for them runs in restore.
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/backup", func(w http.ResponseWriter, r *http.Request) {
		s.report(w, r, http.StatusOK, true, "")
	})
	m.HandleFunc("GET /admin/backup/download", s.download)
	m.HandleFunc("POST /admin/backup/restore", func(w http.ResponseWriter, r *http.Request) { s.restore(w, r, true) })
	m.HandleFunc("POST /setup/restore", func(w http.ResponseWriter, r *http.Request) {
		if settings.Get(r.Context(), s.DB, "core", "setup_done", "") == "1" {
			http.NotFound(w, r)
			return
		}
		s.restore(w, r, false)
	})
}

func (s *Service) download(w http.ResponseWriter, r *http.Request) {
	name := "vanicms-backup-" + time.Now().Format("20060102-150405") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	cw := &countWriter{w: w}
	if err := Export(s.DB, s.DataDir, s.Version, cw); err != nil {
		log.Printf("backup: %v", err)
		if cw.n == 0 { // nothing sent yet, so the browser can still get an error page
			w.Header().Del("Content-Type")
			w.Header().Del("Content-Disposition")
			http.Error(w, i18n.T(web.Locale(r), "backup.error.export"), http.StatusInternalServerError)
		}
		return
	}
	s.audit(r, "backup.download", name)
}

// restore stages an uploaded backup. admin is false for the setup page on a fresh install.
func (s *Service) restore(w http.ResponseWriter, r *http.Request, admin bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		s.report(w, r, http.StatusRequestEntityTooLarge, admin, "backup.error.size")
		return
	}
	if !csrf.Verify(r) {
		http.Error(w, i18n.T(web.Locale(r), "backup.error.form"), http.StatusForbidden)
		return
	}
	if r.FormValue("confirm") != "1" {
		s.report(w, r, http.StatusUnprocessableEntity, admin, "backup.error.confirm")
		return
	}
	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		s.report(w, r, http.StatusUnprocessableEntity, admin, "backup.error.nofile")
		return
	}
	if err := s.stageUpload(files[0]); err != nil {
		s.report(w, r, http.StatusUnprocessableEntity, admin, err.Error())
		return
	}
	if admin {
		s.audit(r, "backup.restore_staged", files[0].Filename)
	}
	s.report(w, r, http.StatusOK, admin, "backup.staged")
}

func (s *Service) stageUpload(fh *multipart.FileHeader) error {
	src, err := fh.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(s.DataDir, "upload-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, src)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return Stage(tmp.Name(), s.DataDir)
}

func (s *Service) report(w http.ResponseWriter, r *http.Request, status int, admin bool, msg string) {
	web.Render(w, r, status, "backup.html", map[string]any{"Title": "backup.title", "Admin": admin,
		"Staged": Pending(s.DataDir), "Message": msg, "Error": status >= http.StatusBadRequest})
}

func (s *Service) audit(r *http.Request, action, detail string) {
	_, _ = s.DB.ExecContext(r.Context(),
		`INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), ?, 'site', NULL, ?)`,
		auth.UserID(r, s.DB), action, detail)
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
