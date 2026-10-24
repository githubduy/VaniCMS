package plugins

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// listenEvents serves the callback socket of a plugin. The events the plugin emits arrive here, one POST each.
func (m *Manager) listenEvents(p *Plugin) error {
	ln, err := net.Listen("unix", p.callback)
	if err != nil {
		return err
	}
	p.cbSrv = &http.Server{Handler: m.events(p), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = p.cbSrv.Serve(ln) }()
	return nil
}

// events accepts POST /_vani/event from the plugin that holds the token, and gives the event to the hooks.
func (m *Manager) events(p *Plugin) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_vani/event" ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get(sdk.HeaderToken)), []byte(p.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var ev struct {
			Name string         `json:"name"`
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&ev); err != nil || ev.Name == "" {
			http.Error(w, "malformed event", http.StatusBadRequest)
			return
		}
		if m.Bus != nil {
			m.Bus.Fire(context.Background(), ev.Name, ev.Data)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// stopEvents closes the callback socket of a plugin.
func (p *Plugin) stopEvents() {
	if p.cbSrv != nil {
		_ = p.cbSrv.Close()
		p.cbSrv = nil
	}
	_ = os.Remove(p.callback)
}
