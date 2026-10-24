// Package migrations embeds the core SQL migrations. Plugins ship their own.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
