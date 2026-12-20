// Package migrations embeds the numbered SQL migrations so the API and the
// migrate CLI can apply them without shipping separate files at runtime.
package migrations

import "embed"

// FS contains every up/down migration file in this directory.
//
//go:embed *.sql
var FS embed.FS
