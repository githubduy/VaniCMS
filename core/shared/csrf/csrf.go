// Package csrf protects every state-changing request with a token that another website cannot read.
//
// The token lives in an HttpOnly cookie and must come back in a form field (or the X-CSRF-Token header).
// The middleware also writes the field into every HTML form and a <meta name="csrf-token"> tag into
// every HTML page, so themes, plugins and admin pages need no code for it.
//
// Two details matter for other code:
//   - Plugins receive the request body after this check, so forms sent to plugins must be
//     application/x-www-form-urlencoded (the middleware reads that body and restores it).
//   - Multipart uploads are not read here. A handler that accepts one lists its path in Protect and
//     calls Verify after its own size-limited parse.
package csrf

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/shared/httpx"
)

const (
	CookieName = "vani_csrf"
	FieldName  = "csrf"
	HeaderName = "X-CSRF-Token"

	maxURLEncoded = 1 << 20 // forms are small
)

var (
	errTooLarge  = errors.New("form too large")
	errMultipart = errors.New("multipart form without a token header")

	postFormRe = regexp.MustCompile(`(?i)<form\b[^>]*\bmethod\s*=\s*["']?post\b[^>]*>`)
	headEndRe  = regexp.MustCompile(`(?i)</head\s*>`)
)

// Protect wraps next. Unsafe requests need a matching token; HTML responses get the token added.
// deferred lists paths whose multipart uploads the handler checks itself with Verify.
func Protect(next http.Handler, deferred ...string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := cookieToken(r)
		if !ok {
			tok = newToken()
			http.SetCookie(w, &http.Cookie{Name: CookieName, Value: tok, Path: "/", HttpOnly: true,
				SameSite: http.SameSiteLaxMode, Secure: httpx.IsHTTPS(r)})
		}
		if unsafeMethod(r.Method) && !isDeferred(r, deferred) {
			sent, err := submitted(r)
			if err != nil || subtle.ConstantTimeCompare([]byte(tok), []byte(sent)) != 1 {
				http.Error(w, "Your form has expired or is invalid. Reload the page and try again.", http.StatusForbidden)
				return
			}
		}
		ww := &writer{ResponseWriter: w, token: tok}
		next.ServeHTTP(ww, r)
		ww.finish()
	})
}

// Verify checks the token of a request whose body the handler parsed itself (a deferred multipart path).
func Verify(r *http.Request) bool {
	tok, ok := cookieToken(r)
	if !ok {
		return false
	}
	sent := r.Header.Get(HeaderName)
	if sent == "" {
		sent = r.FormValue(FieldName)
	}
	return subtle.ConstantTimeCompare([]byte(tok), []byte(sent)) == 1
}

func unsafeMethod(m string) bool {
	return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch || m == http.MethodDelete
}

func isMultipart(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data")
}

func isDeferred(r *http.Request, paths []string) bool {
	if !isMultipart(r) {
		return false
	}
	for _, p := range paths {
		if r.URL.Path == p {
			return true
		}
	}
	return false
}

func cookieToken(r *http.Request) (string, bool) {
	c, err := r.Cookie(CookieName)
	if err != nil || len(c.Value) != 32 {
		return "", false
	}
	if _, err := hex.DecodeString(c.Value); err != nil {
		return "", false
	}
	return c.Value, true
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// submitted returns the token a request carries. A urlencoded body is read and put back, so the next
// handler (possibly a plugin behind the proxy) still gets it.
func submitted(r *http.Request) (string, error) {
	if h := r.Header.Get(HeaderName); h != "" {
		return h, nil
	}
	if isMultipart(r) {
		return "", errMultipart
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
		return "", nil
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxURLEncoded+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxURLEncoded {
		return "", errTooLarge
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	vals, err := url.ParseQuery(string(body))
	if err != nil {
		return "", err
	}
	return vals.Get(FieldName), nil
}

// inject adds the token field after every POST form and a meta tag before </head>.
func inject(body []byte, token string) []byte {
	field := []byte(`<input type="hidden" name="` + FieldName + `" value="` + token + `">`)
	body = postFormRe.ReplaceAllFunc(body, func(tag []byte) []byte {
		out := make([]byte, 0, len(tag)+len(field))
		return append(append(out, tag...), field...)
	})
	meta := []byte(`<meta name="csrf-token" content="` + token + `">`)
	loc := headEndRe.FindIndex(body)
	if loc == nil {
		return body
	}
	var out bytes.Buffer
	out.Grow(len(body) + len(meta))
	out.Write(body[:loc[0]])
	out.Write(meta)
	out.Write(body[loc[0]:])
	return out.Bytes()
}

// writer buffers HTML responses so the token can be added; other responses pass straight through.
type writer struct {
	http.ResponseWriter
	token  string
	status int
	html   bool
	buf    bytes.Buffer
}

func (w *writer) WriteHeader(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
	if strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		w.html = true
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *writer) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	if w.html {
		return w.buf.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *writer) finish() {
	if !w.html {
		return
	}
	body := inject(w.buf.Bytes(), w.token)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.ResponseWriter.WriteHeader(w.status)
	_, _ = w.ResponseWriter.Write(body)
}
