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
}

// WriteManifest encodes m as JSON, filling in the protocol version.
func WriteManifest(w io.Writer, m Manifest) error {
	m.Protocol = ProtocolVersion
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}
