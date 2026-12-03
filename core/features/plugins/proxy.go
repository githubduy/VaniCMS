package plugins

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httputil"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/features/apitokens"
	"github.com/vanicms/vanicms/sdk"
)

// Mount registers every plugin route on mux, proxied to the plugin process.
// A route that clashes with an existing pattern is reported instead of panicking.
func (m *Manager) Mount(mux *http.ServeMux) (errs []error) {
	for _, p := range m.list {
		h := p.proxy(m)
		for _, route := range p.Manifest.Routes {
			func() {
				defer func() {
					if r := recover(); r != nil {
						errs = append(errs, fmt.Errorf("plugin %s route %q: %v", p.Manifest.ID, route, r))
					}
				}()
				mux.Handle(route, h)
			}()
		}
	}
	return errs
}

// Open reports whether a running plugin declared the request's method and path as a webhook (see sdk.Plugin.Webhook).
// Those requests skip the form-token check, because the sender has no token; the plugin checks the signature.
func (m *Manager) Open(r *http.Request) bool {
	want := r.Method + " " + r.URL.Path
	for _, p := range m.list {
		if !p.Up() {
			continue
		}
		for _, pattern := range p.Manifest.Webhooks {
			if pattern == want {
				return true
			}
		}
	}
	return false
}

// Variants lists site variants offered by running plugins (id → plugin name).
func (m *Manager) Variants() map[string]string {
	out := map[string]string{}
	for _, p := range m.list {
		if p.Manifest.SiteVariant != "" {
			out[p.Manifest.SiteVariant] = p.Manifest.Name
		}
	}
	return out
}

// AdminLinks collects dashboard entries from all plugins.
func (m *Manager) AdminLinks() []sdk.Link {
	var out []sdk.Link
	for _, p := range m.list {
		out = append(out, p.Manifest.Admin...)
	}
	return out
}

func (p *Plugin) proxy(m *Manager) http.Handler {
	userOf := m.UserOf
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host = "http", "plugin"
			r.Out.Header.Set(sdk.HeaderToken, p.token)
			// Identity comes from the core session only; whatever the visitor sent is dropped.
			r.Out.Header.Del(sdk.HeaderUser)
			r.Out.Header.Del(sdk.HeaderRole)
			r.Out.Header.Del(sdk.HeaderThemeDir)
			// The API token headers come from the API gate only; a visitor's copy is dropped on every route.
			r.Out.Header.Del(apitokens.HeaderScopes)
			r.Out.Header.Del(apitokens.HeaderID)
			if g, ok := apitokens.GrantFrom(r.In.Context()); ok {
				r.Out.Header.Set(apitokens.HeaderScopes, strings.Join(g.Scopes, ","))
				r.Out.Header.Set(apitokens.HeaderID, strconv.FormatInt(g.ID, 10))
			}
			if m.ThemeDir != nil {
				if dir := m.ThemeDir(r.In); dir != "" {
					r.Out.Header.Set(sdk.HeaderThemeDir, base64.RawURLEncoding.EncodeToString([]byte(dir)))
				}
			}
			r.Out.Header.Set(sdk.HeaderLocale, locale(m, r.In))
			if m.Format != nil {
				f := m.Format(r.In)
				r.Out.Header.Set(sdk.HeaderDate, f.DateStyle)
				r.Out.Header.Set(sdk.HeaderNumber, f.NumberStyle)
				r.Out.Header.Set(sdk.HeaderTimezone, f.Zone)
			}
			if userOf != nil {
				if id, role := userOf(r.In); id > 0 {
					r.Out.Header.Set(sdk.HeaderUser, strconv.FormatInt(id, 10))
					r.Out.Header.Set(sdk.HeaderRole, role)
				}
			}
		},
		Transport:      p.client.Transport,
		ModifyResponse: m.themeResponse,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			unavailable(w, p.Manifest.Name)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.live()[p.manifest().ID] {
			unavailable(w, p.Manifest.Name)
			return
		}
		rp.ServeHTTP(w, withOriginal(r))
	})
}

func locale(m *Manager, r *http.Request) string {
	if m.Locale != nil {
		return m.Locale(r)
	}
	return "en"
}

func unavailable(w http.ResponseWriter, name string) {
	w.Header().Set("Retry-After", "5")
	http.Error(w, name+" is restarting, please try again in a few seconds.", http.StatusServiceUnavailable)
}
