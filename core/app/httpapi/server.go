// Package httpapi wires HTTP routes. M0: hello page and health check only.
package httpapi

import (
	"database/sql"
	"html/template"
	"net/http"
)

// Server holds what handlers need.
type Server struct {
	DB      *sql.DB
	Version string
}

// Handler returns the root handler.
func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", s.home)
	m.HandleFunc("GET /healthz", s.health)
	return m
}

var homeTpl = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Name}}</title></head>
<body><main><h1>Hello from {{.Name}}</h1><p>Version {{.Version}}</p></main></body></html>`))

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	name := "VaniCMS"
	_ = s.DB.QueryRowContext(r.Context(), `SELECT value FROM settings WHERE owner='core' AND key='site_name'`).Scan(&name)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = homeTpl.Execute(w, map[string]string{"Name": name, "Version": s.Version})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.PingContext(r.Context()); err != nil {
		http.Error(w, "db: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true,"version":"` + s.Version + `"}`))
}
