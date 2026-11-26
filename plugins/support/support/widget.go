package support

import (
	_ "embed"
	"net/http"
)

// widgetJS is the chat button and panel that every public page loads.
//
//go:embed assets/widget.js
var widgetJS string

// widgetPath is the script the module adds to every public page (see Register).
const widgetPath = "/ho-tro/widget.js"

// widget serves the chat widget script.
func (s *Service) widget(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(widgetJS))
}
