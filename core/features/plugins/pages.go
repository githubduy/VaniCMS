package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// Renderer turns a plugin page envelope into the final response (theme layout or Markdown).
type Renderer func(r *http.Request, p sdk.Page) (status int, contentType string, body []byte)

type origKey struct{}

// withOriginal remembers the visitor's request so the renderer sees the real path (e.g. "/" for the home page).
func withOriginal(r *http.Request) *http.Request {
	if r.Context().Value(origKey{}) != nil {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), origKey{}, r))
}

func original(r *http.Request) *http.Request {
	if o, ok := r.Context().Value(origKey{}).(*http.Request); ok {
		return o
	}
	return r
}

// themeResponse rewrites a page envelope from a plugin into themed HTML (ReverseProxy.ModifyResponse).
func (m *Manager) themeResponse(res *http.Response) error {
	if m.Render == nil || res.Header.Get("Content-Type") != sdk.PageContentType {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	res.Body.Close()
	if err != nil {
		return err
	}
	var p sdk.Page
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if p.Status == 0 {
		p.Status = res.StatusCode
	}
	status, ct, body := m.Render(original(res.Request), p)
	res.StatusCode, res.Status = status, strconv.Itoa(status)+" "+http.StatusText(status)
	res.Header.Set("Content-Type", ct)
	res.Header.Set("Content-Length", strconv.Itoa(len(body)))
	res.ContentLength = int64(len(body))
	res.Body = io.NopCloser(bytes.NewReader(body))
	return nil
}

// Nav returns the public navigation links of all plugins.
func (m *Manager) Nav() []sdk.Link {
	var out []sdk.Link
	for _, p := range m.list {
		out = append(out, p.Manifest.Nav...)
	}
	return out
}

// Home returns a handler rendering the home page of the plugin that provides variant, or nil.
func (m *Manager) Home(variant string) http.Handler {
	for _, p := range m.list {
		if p.Manifest.SiteVariant == variant && p.Manifest.Home != "" {
			h, path := p.proxy(m), p.Manifest.Home
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r = withOriginal(r)
				r2 := r.Clone(r.Context())
				r2.URL.Path, r2.URL.RawPath = path, ""
				h.ServeHTTP(w, r2)
			})
		}
	}
	return nil
}

// Index collects the public URLs announced by plugins (sitemap, llms.txt, feed). Slow or failing plugins are skipped.
func (m *Manager) Index(ctx context.Context) []sdk.Entry {
	var out []sdk.Entry
	for _, p := range m.list {
		if !p.Manifest.HasIndex || !p.Up() {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		req, _ := http.NewRequestWithContext(cctx, "GET", "http://plugin/_vani/index", nil)
		req.Header.Set(sdk.HeaderToken, p.token)
		res, err := p.client.Do(req)
		if err == nil {
			var es []sdk.Entry
			if res.StatusCode == http.StatusOK && json.NewDecoder(res.Body).Decode(&es) == nil {
				out = append(out, es...)
			}
			res.Body.Close()
		}
		cancel()
	}
	return out
}

// Scripts lists the scripts of the running plugins that every public page loads (see sdk.Plugin.Script).
func (m *Manager) Scripts() []string {
	live := m.live()
	var out []string
	for _, p := range m.list {
		if live[p.manifest().ID] {
			out = append(out, p.Manifest.Scripts...)
		}
	}
	return out
}
