package sdk

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

// Environment variables the core sets when it starts a plugin.
const (
	EnvSocket   = "VANI_SOCKET"   // unix socket path the plugin must listen on
	EnvToken    = "VANI_TOKEN"    // shared secret; every request from the core carries it
	EnvDB       = "VANI_DB"       // path of the site SQLite file
	EnvCallback = "VANI_CALLBACK" // unix socket the plugin sends its events to
)

// Headers set by the core on proxied requests.
const (
	HeaderToken    = "X-Vani-Token"
	HeaderUser     = "X-Vani-User"      // authenticated user id, empty for visitors
	HeaderRole     = "X-Vani-Role"      // role of that user, e.g. "admin"
	HeaderDate     = "X-Vani-Date"      // date style of the request's language, a key of DateStyles
	HeaderNumber   = "X-Vani-Number"    // number style of the request's language, a key of NumberStyles
	HeaderTimezone = "X-Vani-Timezone"  // site time zone, an IANA name such as "Asia/Ho_Chi_Minh"
	HeaderThemeDir = "X-Vani-Theme-Dir" // folder of the active theme in the data folder, base64url; empty for built-in themes
)

// HookFunc handles a hook call. The return value is sent back as JSON (filters use it).
type HookFunc func(payload json.RawMessage) (any, error)

// Plugin collects routes and hooks, then serves them to the core.
type Plugin struct {
	manifest Manifest
	mux      *http.ServeMux
	hooks    map[string]HookFunc
	index    func(context.Context) ([]Entry, error)
	checks   func(context.Context) []Check
}

// New starts describing a plugin.
func New(m Manifest) *Plugin {
	return &Plugin{manifest: m, mux: http.NewServeMux(), hooks: map[string]HookFunc{}}
}

// Handle registers a public route; the core mounts the same pattern and proxies it here.
func (p *Plugin) Handle(pattern string, h http.HandlerFunc) {
	p.manifest.Routes = append(p.manifest.Routes, pattern)
	p.mux.HandleFunc(pattern, h)
}

// Webhook registers a route that another service calls with its own signature instead of the form token, such as a
// payment provider's callback. The handler must check that signature itself. The pattern is matched exactly (method
// and path), so it may not contain wildcards.
func (p *Plugin) Webhook(pattern string, h http.HandlerFunc) {
	p.manifest.Webhooks = append(p.manifest.Webhooks, pattern)
	p.Handle(pattern, h)
}

// OnHook subscribes to a core hook.
func (p *Plugin) OnHook(name string, fn HookFunc) {
	p.manifest.Hooks = append(p.manifest.Hooks, name)
	p.hooks[name] = fn
}

// Requires names the plugins this one needs. The core starts this plugin only when each of them runs too.
func (p *Plugin) Requires(ids ...string) {
	p.manifest.Requires = append(p.manifest.Requires, ids...)
}

// Migration adds a SQL migration; tables must be prefixed with the plugin id + "_".
func (p *Plugin) Migration(name, sql string) {
	if p.manifest.Migrations == nil {
		p.manifest.Migrations = map[string]string{}
	}
	p.manifest.Migrations[name] = sql
}

// AdminLinkFor adds an entry to the owner's dashboard that only users with the capability see.
func (p *Plugin) AdminLinkFor(capability, name, url string) {
	p.manifest.Admin = append(p.manifest.Admin, Link{Name: name, URL: url, Cap: capability})
}

// AdminLink adds an entry to the core admin dashboard.
func (p *Plugin) AdminLink(name, url string) {
	p.manifest.Admin = append(p.manifest.Admin, Link{Name: name, URL: url})
}

// User returns the user the core authenticated for this request (0, "" for visitors).
// Only trust it because every request passed the token check.
func User(r *http.Request) (id int64, role string) {
	id, _ = strconv.ParseInt(r.Header.Get(HeaderUser), 10, 64)
	return id, r.Header.Get(HeaderRole)
}

// Manifest returns what the plugin will announce.
func (p *Plugin) Manifest() Manifest {
	m := p.manifest
	m.Protocol = ProtocolVersion
	return m
}

// Run serves the plugin until the core goes away (stdin closes).
func (p *Plugin) Run() error {
	if len(os.Args) > 1 && os.Args[1] == "--manifest" {
		return WriteManifest(os.Stdout, p.Manifest())
	}
	sock, token := os.Getenv(EnvSocket), os.Getenv(EnvToken)
	if sock == "" || token == "" {
		return errors.New("this plugin is started by vanicms; run with --manifest to inspect it")
	}
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	// The core holds our stdin; EOF means it exited, so we exit too.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	}()
	srv := &http.Server{Handler: p.handler(token), ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

func (p *Plugin) handler(token string) http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /_vani/manifest", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, p.Manifest())
	})
	m.HandleFunc("POST /_vani/hook/{name}", func(w http.ResponseWriter, r *http.Request) {
		fn, ok := p.hooks[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		out, err := fn(body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, out)
	})
	m.HandleFunc("GET /_vani/index", func(w http.ResponseWriter, r *http.Request) {
		if p.index == nil {
			writeJSON(w, []Entry{})
			return
		}
		entries, err := p.index(withLocale(r))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, entries)
	})
	m.HandleFunc("GET /_vani/checks", p.serveChecks)
	m.Handle("/", p.mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(HeaderToken)), []byte(token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		m.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
