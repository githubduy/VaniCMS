package plugins

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// Checks collects the readiness checks of all plugins. A plugin that is down, or does not answer,
// fails its own check, so the store cannot be published while a part of it is missing.
func (m *Manager) Checks(ctx context.Context) []sdk.Check {
	var out []sdk.Check
	for _, p := range m.list {
		if !p.Up() {
			out = append(out, sdk.Check{Label: p.Manifest.Name + " is running", OK: false, Detail: "restarting or stopped"})
			continue
		}
		if !p.Manifest.HasChecks {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		req, _ := http.NewRequestWithContext(cctx, "GET", "http://plugin/_vani/checks", nil)
		req.Header.Set(sdk.HeaderToken, p.token)
		res, err := p.client.Do(req)
		if err != nil {
			out = append(out, sdk.Check{Label: p.Manifest.Name + " is responding", OK: false, Detail: "no answer"})
		} else {
			var cs []sdk.Check
			if res.StatusCode == http.StatusOK && json.NewDecoder(res.Body).Decode(&cs) == nil {
				out = append(out, cs...)
			}
			res.Body.Close()
		}
		cancel()
	}
	return out
}
