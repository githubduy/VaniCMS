package sdk

import (
	"context"
	"net/http"
)

// Check is one readiness item on the owner's dashboard. The store can be published only when every check passes.
type Check struct {
	Label  string `json:"label"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
	URL    string `json:"url,omitempty"` // where the owner fixes it, e.g. /admin/shop/products
}

// Checks registers the readiness checks of this plugin.
func (p *Plugin) Checks(fn func(context.Context) []Check) {
	p.manifest.HasChecks = true
	p.checks = fn
}

func (p *Plugin) serveChecks(w http.ResponseWriter, r *http.Request) {
	var cs []Check
	if p.checks != nil {
		cs = p.checks(withLocale(r))
	}
	if cs == nil {
		cs = []Check{}
	}
	writeJSON(w, cs)
}
