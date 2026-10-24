// Package httpx holds small HTTP helpers shared by features.
package httpx

import (
	"net/http"
	"strings"
)

// BaseURL is the public origin: the site_url setting (via get), else the request's scheme and host.
func BaseURL(r *http.Request, get func(key string) string) string {
	if u := strings.TrimRight(get("site_url"), "/"); u != "" {
		return u
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
