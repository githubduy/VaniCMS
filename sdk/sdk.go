// Package sdk is the only package a VaniCMS plugin may import.
// M0: protocol version and manifest type. The transport (named pipe + RPC) lands in M1.
package sdk

import (
	"encoding/json"
	"io"
)

// ProtocolVersion is checked during the handshake; the core refuses unknown versions.
const ProtocolVersion = 1

// Manifest is what a plugin announces to the core when it starts.
type Manifest struct {
	Protocol    int      `json:"protocol"`
	ID          string   `json:"id"`
	Version     string   `json:"version"`
	Name        string   `json:"name"`
	SiteVariant string   `json:"site_variant,omitempty"` // e.g. "webshop"
	Routes      []string `json:"routes,omitempty"`       // "GET /shop/{slug}"
	Hooks       []string `json:"hooks,omitempty"`        // "order.created"
	Webhooks    []string `json:"webhooks,omitempty"`     // "POST /pay/stripe/webhook": routes that skip the form-token check
	Scripts     []string `json:"scripts,omitempty"`      // site-relative script URLs the core loads on every public page
	Requires    []string `json:"requires,omitempty"`     // plugins that must run too, e.g. "shop"
	// Migrations are applied by the core (owner = ID) before any route is mounted.
	Migrations map[string]string `json:"migrations,omitempty"`
	Admin      []Link            `json:"admin,omitempty"` // entries for the admin dashboard
	Nav        []Link            `json:"nav,omitempty"`   // public navigation links
	Home       string            `json:"home,omitempty"`  // path rendered as the site home page
	HasIndex   bool              `json:"has_index,omitempty"`
	HasChecks  bool              `json:"has_checks,omitempty"`
	Strings    Catalog           `json:"strings,omitempty"`
}

// Link is an admin menu entry.
type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Cap  string `json:"cap,omitempty"` // capability needed to see the link; empty = everyone
}

// WriteManifest encodes m as JSON, filling in the protocol version.
func WriteManifest(w io.Writer, m Manifest) error {
	m.Protocol = ProtocolVersion
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}
