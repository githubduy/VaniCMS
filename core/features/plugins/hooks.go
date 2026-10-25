// Hooks from the core to the plugins. A plugin lists the hooks it wants in its manifest. An action is queued for each
// plugin that wants it and delivered in order, and a failed delivery is tried again. A filter is asked for its value
// at once and gets FilterTimeout to answer; a plugin that is slower, or fails, is skipped and logged.
package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// FilterTimeout is how long a filter may take to answer.
var FilterTimeout = 200 * time.Millisecond

// hookRetry is the wait before the second try of a failed action; the wait before the third try is twice as long.
var hookRetry = 500 * time.Millisecond

// deliveryTries is how many times an action is tried before it is given up.
const deliveryTries = 3

// queueSize is how many actions may wait for one plugin before new ones are dropped.
const queueSize = 64

// hookJob is one action waiting for one plugin.
type hookJob struct {
	name string
	body []byte
}

// subscribes reports whether the plugin is running and listed the hook.
func (p *Plugin) subscribes(name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.up {
		return false
	}
	for _, h := range p.Manifest.Hooks {
		if h == name {
			return true
		}
	}
	return false
}

// subscribed returns the running plugins that listed the hook, in the order they were started.
func (m *Manager) subscribed(name string) []*Plugin {
	live := m.live()
	var out []*Plugin
	for _, p := range m.list {
		if live[p.manifest().ID] && p.subscribes(name) {
			out = append(out, p)
		}
	}
	return out
}

// Filter gives the value to the plugins that filter the hook, one after another, and returns the value the last of
// them leaves. A plugin that does not answer within FilterTimeout, or answers badly, leaves the value as it is.
func (m *Manager) Filter(ctx context.Context, name, value string) string {
	for _, p := range m.subscribed(name) {
		body, _ := json.Marshal(value)
		fctx, cancel := context.WithTimeout(ctx, FilterTimeout)
		out, err := m.post(fctx, p, name, body)
		cancel()
		if err != nil {
			log.Printf("plugin %s: filter %s skipped: %v", p.manifest().ID, name, err)
			continue
		}
		var next string
		if err := json.Unmarshal(out, &next); err != nil {
			log.Printf("plugin %s: filter %s skipped, the answer is not text: %v", p.manifest().ID, name, err)
			continue
		}
		value = next
	}
	return value
}

// Act queues the action for each plugin that listed it. It does not wait for the deliveries.
func (m *Manager) Act(name string, payload map[string]any) {
	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("hooks: action %s not sent: %v", name, err)
		return
	}
	for _, p := range m.subscribed(name) {
		select {
		case p.jobs <- hookJob{name: name, body: body}:
		default:
			log.Printf("plugin %s: action %s dropped, its queue is full", p.manifest().ID, name)
		}
	}
}

// work delivers the queued actions of one plugin until the manager stops. The plugin gets them one at a time.
func (m *Manager) work(p *Plugin) {
	for {
		select {
		case <-m.ctx.Done():
			return
		case j := <-p.jobs:
			m.deliver(p, j)
		}
	}
}

// deliver tries one action until the plugin takes it, or gives it up after deliveryTries tries.
func (m *Manager) deliver(p *Plugin, j hookJob) {
	var err error
	for try := 1; try <= deliveryTries; try++ {
		ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
		_, err = m.post(ctx, p, j.name, j.body)
		cancel()
		if err == nil || m.ctx.Err() != nil {
			return
		}
		if try < deliveryTries {
			time.Sleep(time.Duration(try) * hookRetry)
		}
	}
	log.Printf("plugin %s: action %s not delivered after %d tries: %v", p.manifest().ID, j.name, deliveryTries, err)
}

// post sends one hook call to a plugin and returns its answer. Any status but 200 is an error.
func (m *Manager) post(ctx context.Context, p *Plugin, name string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://plugin/_vani/hook/"+name, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(sdk.HeaderToken, p.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	return out, nil
}
