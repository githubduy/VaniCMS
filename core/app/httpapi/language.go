package httpapi

import (
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/httpx"
)

// language stores the visitor's language in a cookie and sends them back to the page they came from.
// Only local paths are accepted as the way back.
func (s *Server) language(w http.ResponseWriter, r *http.Request) {
	if to := r.URL.Query().Get("to"); i18n.Known(to) {
		http.SetCookie(w, &http.Cookie{Name: i18n.CookieName, Value: to, Path: "/", MaxAge: 365 * 24 * 3600,
			SameSite: http.SameSiteLaxMode, Secure: httpx.IsHTTPS(r)})
	}
	back := r.URL.Query().Get("back")
	if !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") || strings.ContainsAny(back, "\\\r\n") {
		back = "/"
	}
	http.Redirect(w, r, back, http.StatusSeeOther)
}
