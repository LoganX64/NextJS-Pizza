package httpserver_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	yaml "github.com/goccy/go-yaml"

	"github.com/LoganX64/NextJS-Pizza/backend/docs"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
)

type openAPIOperation struct {
	OperationID    string                 `yaml:"operationId"`
	Security       []map[string][]string  `yaml:"security"`
	RequestBody    *openAPIRequestBody    `yaml:"requestBody"`
	RequestExample *openAPIRequestExample `yaml:"x-request-example"`
	Parameters     []map[string]any       `yaml:"parameters"`
	Responses      map[string]any         `yaml:"responses"`
}

type openAPIRequestBody struct {
	Content map[string]openAPIMediaType `yaml:"content"`
}

type openAPIMediaType struct {
	Schema  any `yaml:"schema"`
	Example any `yaml:"example"`
}

type openAPIRequestExample struct {
	Method  string            `yaml:"method"`
	Path    string            `yaml:"path"`
	Headers map[string]string `yaml:"headers"`
	Body    any               `yaml:"body"`
}

type openAPISpec struct {
	Paths      map[string]map[string]openAPIOperation `yaml:"paths"`
	Components struct {
		Schemas map[string]any `yaml:"schemas"`
	} `yaml:"components"`
}

func parseEmbeddedContract(t *testing.T) openAPISpec {
	t.Helper()
	var spec openAPISpec
	if err := yaml.Unmarshal(docs.OpenAPISpec, &spec); err != nil {
		t.Fatalf("parse embedded openapi.yaml: %v", err)
	}
	return spec
}

func TestEmbeddedOpenAPIContractMatchesCommittedFile(t *testing.T) {
	committed, err := os.ReadFile(filepath.Join("..", "..", "docs", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read committed openapi.yaml: %v", err)
	}
	if string(committed) != string(docs.OpenAPISpec) {
		t.Fatal("embedded openAPI spec differs from backend/docs/openapi.yaml (drift)")
	}

	app := newTestApp(t, nil)
	w := app.do(http.MethodGet, "/docs/openapi.yaml", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("/docs/openapi.yaml status = %d, want 200", w.Code)
	}
	if w.Body.String() != string(committed) {
		t.Fatal("served openAPI spec differs from committed backend/docs/openapi.yaml (drift)")
	}
	if got := w.Header().Get("Content-Type"); !strings.Contains(got, "yaml") {
		t.Errorf("/docs/openapi.yaml Content-Type = %q, want yaml", got)
	}
	if got := w.Header().Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'self'") || !strings.Contains(got, "frame-ancestors 'none'") {
		t.Errorf("/docs/openapi.yaml CSP = %q", got)
	}
}

func TestOpenAPIContractCountsExamplesAndOpsExclusion(t *testing.T) {
	spec := parseEmbeddedContract(t)

	if got := len(spec.Components.Schemas); got != 132 {
		t.Errorf("schemas = %d, want 132", got)
	}
	if got := len(spec.Paths); got != 68 {
		t.Errorf("paths = %d, want 68", got)
	}

	allowedMethods := map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true}
	operationCount := 0
	seenIDs := make(map[string]string)

	for path, pathItem := range spec.Paths {
		for method, op := range pathItem {
			if !allowedMethods[method] {
				continue
			}
			operationCount++
			label := strings.ToUpper(method) + " " + path
			if op.OperationID == "" {
				t.Errorf("%s: missing operationId", label)
			} else if prev, dup := seenIDs[op.OperationID]; dup {
				t.Errorf("%s: duplicate operationId %q (also %s)", label, op.OperationID, prev)
			} else {
				seenIDs[op.OperationID] = label
			}
			if len(op.Responses) == 0 {
				t.Errorf("%s: missing responses", label)
			}
			if op.RequestExample == nil {
				t.Errorf("%s: missing x-request-example", label)
				continue
			}
			if op.RequestExample.Method != strings.ToUpper(method) {
				t.Errorf("%s: x-request-example method = %q", label, op.RequestExample.Method)
			}
			if !strings.HasPrefix(op.RequestExample.Path, concretePathPrefix(path)) {
				t.Errorf("%s: x-request-example path = %q", label, op.RequestExample.Path)
			}
			if strings.ContainsAny(op.RequestExample.Path, "{}") {
				t.Errorf("%s: x-request-example path still has a placeholder: %q", label, op.RequestExample.Path)
			}
			if op.RequestBody != nil {
				media, ok := op.RequestBody.Content["application/json"]
				if !ok {
					t.Errorf("%s: requestBody missing application/json", label)
				} else {
					if media.Example == nil {
						t.Errorf("%s: requestBody application/json missing example", label)
					}
					if op.RequestExample.Body == nil {
						t.Errorf("%s: x-request-example missing body for requestBody operation", label)
					}
				}
			}
		}
	}

	if operationCount != 88 {
		t.Errorf("operations = %d, want 88", operationCount)
	}

	for _, opsPath := range []string{"/docs", "/redoc", "/metrics", "/debug/pprof"} {
		for path := range spec.Paths {
			if path == opsPath || strings.HasPrefix(path, opsPath+"/") {
				t.Errorf("ops path %q must not be part of openapi.yaml", path)
			}
		}
	}
}

func concretePathPrefix(path string) string {
	if idx := strings.Index(path, "{"); idx >= 0 {
		return path[:idx]
	}
	return path
}

func TestOpenAPIDocsServedOutsideProductionOnly(t *testing.T) {
	dev := newTestApp(t, nil)
	for _, route := range []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/docs", "text/html", "swagger-ui"},
		{"/redoc", "text/html", "redoc"},
		{"/docs/openapi.yaml", "application/yaml", "openapi: 3.1.0"},
		{"/docs/assets/swagger-ui.css", "text/css", ""},
		{"/docs/assets/swagger-ui-bundle.js", "javascript", ""},
		{"/docs/assets/swagger-ui-standalone-preset.js", "javascript", ""},
		{"/docs/assets/redoc.standalone.js", "javascript", ""},
	} {
		w := dev.do(http.MethodGet, route.path, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", route.path, w.Code)
		}
		if got := w.Header().Get("Content-Type"); !strings.Contains(got, route.contentType) {
			t.Errorf("%s Content-Type = %q, want %q", route.path, got, route.contentType)
		}
		if route.contains != "" && !strings.Contains(strings.ToLower(w.Body.String()), strings.ToLower(route.contains)) {
			t.Errorf("%s body missing %q", route.path, route.contains)
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s missing baseline security headers", route.path)
		}
		if strings.HasSuffix(route.path, "/docs") || strings.HasSuffix(route.path, "/redoc") {
			if strings.Contains(strings.ToLower(w.Body.String()), "cdn.") || strings.Contains(w.Body.String(), "https://unpkg") {
				t.Errorf("%s appears to reference a CDN", route.path)
			}
		}
		if strings.HasSuffix(route.path, "/docs") || strings.HasSuffix(route.path, "/redoc") {
			if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") {
				t.Errorf("%s CSP does not allow self scripts: %q", route.path, w.Header().Get("Content-Security-Policy"))
			}
		}
	}

	// Unknown asset returns the standard 404 envelope; traversal is never served.
	w := dev.do(http.MethodGet, "/docs/assets/../../go.mod", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown asset status = %d, want 404", w.Code)
	}
	w = dev.do(http.MethodGet, "/docs/assets/does-not-exist.js", nil)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing asset status = %d, want 404", w.Code)
	}

	prod := newTestApp(t, func(cfg *config.Config) {
		cfg.AppEnv = config.EnvProduction
	})
	for _, path := range []string{
		"/docs", "/redoc", "/docs/openapi.yaml",
		"/docs/assets/swagger-ui.css", "/docs/assets/swagger-ui-bundle.js",
	} {
		w := prod.do(http.MethodGet, path, nil)
		if w.Code != http.StatusNotFound {
			t.Errorf("production %s status = %d, want 404", path, w.Code)
		}
		if !strings.Contains(w.Body.String(), `"code":"NOT_FOUND"`) {
			t.Errorf("production %s body = %s, want standard 404 envelope", path, w.Body.String())
		}
	}
}
