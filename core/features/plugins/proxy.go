package plugins

import (
	"fmt"
	"net/http"
	"net/http/httputil"

	"github.com/vanicms/vanicms/sdk"
)

// Mount registers every plugin route on mux, proxied to the plugin process.
// A route that clashes with an existing pattern is reported instead of panicking.
func (m *Manager) Mount(mux *http.ServeMux) (errs []error) {
	for _, p := range m.list {
		h := p.proxy()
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

func (p *Plugin) proxy() http.Handler {
	rp := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host = "http", "plugin"
			r.Out.Header.Set(sdk.HeaderToken, p.token)
			r.Out.Header.Del(sdk.HeaderUser) // set by core auth only (M2+), never by the visitor
		},
		Transport: p.client.Transport,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			unavailable(w, p.Manifest.Name)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !p.Up() {
			unavailable(w, p.Manifest.Name)
			return
		}
		rp.ServeHTTP(w, r)
	})
}

func unavailable(w http.ResponseWriter, name string) {
	w.Header().Set("Retry-After", "5")
	http.Error(w, name+" is restarting, please try again in a few seconds.", http.StatusServiceUnavailable)
}
