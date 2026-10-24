// Package web embeds admin/setup templates and the shared CSS (base + mobile + desktop, loaded by media query).
package web

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
)

//go:embed templates/*.html assets/*
var files embed.FS

// T holds all parsed templates; execute by file name, e.g. "setup.html".
var T = template.Must(template.ParseFS(files, "templates/*.html"))

// Assets serves /assets/* with a long cache (file names change when content changes from M4).
func Assets() http.Handler {
	sub, _ := fs.Sub(files, "assets")
	fsrv := http.StripPrefix("/assets/", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		fsrv.ServeHTTP(w, r)
	})
}

// Render executes a template as an HTML response.
func Render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = T.ExecuteTemplate(w, name, data)
}
