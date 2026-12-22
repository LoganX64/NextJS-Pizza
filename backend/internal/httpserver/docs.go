package httpserver

import (
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/docs"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// docsCSP is the content security policy for the embedded documentation HTML.
// The API CSP forbids all scripts and styles; Swagger UI and ReDoc need their
// own local bundle assets plus inline bootstrap configuration (D92).
const docsCSP = "default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; frame-ancestors 'none'"

const swaggerUIHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Pizzaiolo API - Swagger UI</title>
  <link rel="stylesheet" href="/docs/assets/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="/docs/assets/swagger-ui-bundle.js"></script>
  <script src="/docs/assets/swagger-ui-standalone-preset.js"></script>
  <script>
    window.addEventListener('load', function () {
      window.ui = SwaggerUIBundle({
        url: '/docs/openapi.yaml',
        dom_id: '#swagger-ui',
        deepLinking: true,
        presets: [
          SwaggerUIBundle.presets.apis,
          SwaggerUIStandalonePreset
        ],
        plugins: [SwaggerUIBundle.plugins.DownloadUrl],
        layout: 'StandaloneLayout'
      });
    });
  </script>
</body>
</html>
`

const redocHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Pizzaiolo API - ReDoc</title>
  <style>body { margin: 0; padding: 0; }</style>
</head>
<body>
  <redoc spec-url="/docs/openapi.yaml"></redoc>
  <script src="/docs/assets/redoc.standalone.js"></script>
</body>
</html>
`

// registerDocsRoutes mounts the unauthenticated runtime docs routes. Callers
// must only invoke this when APP_ENV != production (D87).
func (s *Server) registerDocsRoutes() {
	docsGroup := s.engine.Group("/docs")
	docsGroup.GET("", s.handleSwaggerUI)
	docsGroup.GET("/openapi.yaml", s.handleOpenAPISpec)
	docsGroup.GET("/assets/:file", s.handleDocsAsset)
	s.engine.GET("/redoc", s.handleReDoc)
}

func (s *Server) handleSwaggerUI(c *gin.Context) {
	serveDocsHTML(c, swaggerUIHTML)
}

func (s *Server) handleReDoc(c *gin.Context) {
	serveDocsHTML(c, redocHTML)
}

func serveDocsHTML(c *gin.Context, body string) {
	c.Header("Content-Security-Policy", docsCSP)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(body))
}

func (s *Server) handleOpenAPISpec(c *gin.Context) {
	c.Header("Content-Security-Policy", docsCSP)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", docs.OpenAPISpec)
}

func (s *Server) handleDocsAsset(c *gin.Context) {
	name := c.Param("file")
	if name == "" || strings.ContainsAny(name, `/\`) || path.Base(name) != name || strings.HasPrefix(name, ".") {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "asset not found")
		return
	}
	data, err := docs.Assets.ReadFile("assets/" + name)
	if err != nil {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "asset not found")
		return
	}
	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Security-Policy", docsCSP)
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, contentType, data)
}
