// Package docs embeds the OpenAPI contract and the self-contained Swagger UI
// and ReDoc assets served by the runtime API documentation routes (D87).
package docs

import "embed"

// OpenAPISpec is the committed OpenAPI 3.1 contract embedded at build time.
//
//go:embed openapi.yaml
var OpenAPISpec []byte

// Assets contains the offline Swagger UI and ReDoc bundles, styles and
// license notices under the assets/ directory. No CDN is used.
//
//go:embed assets
var Assets embed.FS
