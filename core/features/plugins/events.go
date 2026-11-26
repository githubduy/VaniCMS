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

// eventKeep is how long an event key is remembered: an event with a key seen in this time is answered, not handled.
const eventKeep = 10 * time.Minute

// eventKeyMax is the longest key an event may carry.
const eventKeyMax = 200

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

// events accepts POST /_vani/event from the plugin that holds the token, and gives the event to the hooks. An event
// whose key the plugin has used in the last eventKeep is answered, but not handled again.
func (m *Manager) events(p *Plugin) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_vani/event" ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get(sdk.HeaderToken)), []byte(p.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var ev struct {
			ID   string         `json:"id"`
			Name string         `json:"name"`
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&ev); err != nil || ev.Name == "" || len(ev.ID) > eventKeyMax {
			http.Error(w, "malformed event", http.StatusBadRequest)
			return
		}
		if m.Bus != nil && (ev.ID == "" || m.firstTime(p.manifest().ID+":"+ev.ID)) {
			m.Bus.Fire(context.Background(), ev.Name, ev.Data)
			// Plugins that listed the event name as a hook get it too, so one plugin can react to another's event.
			m.Act(ev.Name, ev.Data)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// firstTime records an event key and reports whether it was new within eventKeep. Older keys are forgotten.
func (m *Manager) firstTime(key string) bool {
	m.seenMu.Lock()
	defer m.seenMu.Unlock()
	if m.seen == nil {
		m.seen = map[string]time.Time{}
	}
	now := time.Now()
	for k, at := range m.seen {
		if now.Sub(at) > eventKeep {
			delete(m.seen, k)
		}
	}
	if _, ok := m.seen[key]; ok {
		return false
	}
	m.seen[key] = now
	return true
}

// stopEvents closes the callback socket of a plugin.
func (p *Plugin) stopEvents() {
	if p.cbSrv != nil {
		_ = p.cbSrv.Close()
		p.cbSrv = nil
	}
	_ = os.Remove(p.callback)
}
