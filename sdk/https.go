package sdk

import (
	"net/http"
	"strings"
)

// IsHTTPS reports whether the visitor used HTTPS, directly or through a reverse proxy.
// Use it to set the Secure flag on cookies the plugin sets.
func IsHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
