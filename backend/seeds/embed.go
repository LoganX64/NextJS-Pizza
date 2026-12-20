// Package seeds exposes the committed catalog snapshot generated from
// client-ui/src/data/menu.ts by scripts/export-menu.mjs.
package seeds

import _ "embed"

// CatalogJSON is the reviewed seed catalog. Regenerate it with:
//
//	node scripts/export-menu.mjs
//
//go:embed catalog.json
var CatalogJSON []byte
