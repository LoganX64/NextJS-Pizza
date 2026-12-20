package httpserver

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	apiCSP            = "default-src 'none'; frame-ancestors 'none'"
	corsAllowMethods  = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	corsAllowHeaders  = "Authorization, Content-Type, Idempotency-Key, X-Client-Type, X-Request-ID"
	corsMaxAgeSeconds = "600"
)

// RequestID assigns a fresh UUID v7 to every request, stores it in the gin
// context and returns it in the X-Request-ID response header.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := ""
		if v7, err := uuid.NewV7(); err == nil {
			id = v7.String()
		} else {
			id = uuid.NewString()
		}
		c.Set(response.RequestIDContextKey, id)
		c.Writer.Header().Set(response.RequestIDHeader, id)
		c.Next()
	}
}

// Recovery catches handler panics, logs them without request headers or
// bodies, and returns the standard 500 error envelope.
func Recovery(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			logger.Error("panic recovered",
				"panic", fmt.Sprint(recovered),
				"path", c.Request.URL.Path,
				"request_id", c.GetString(response.RequestIDContextKey),
				"stack", string(debug.Stack()),
			)
			if !c.Writer.Written() {
				response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
			} else {
				c.Abort()
			}
		}()
		c.Next()
	}
}

// AccessLog writes one structured JSON log line per request. It never logs
// query strings, headers, request bodies or response bodies (D89).
func AccessLog(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		started := time.Now()
		defer func() {
			status := c.Writer.Status()
			level := slog.LevelInfo
			switch {
			case status >= 500:
				level = slog.LevelError
			case status >= 400:
				level = slog.LevelWarn
			}
			logger.Log(c.Request.Context(), level, "http request",
				"request_id", c.GetString(response.RequestIDContextKey),
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"status", status,
				"latency_ms", float64(time.Since(started).Microseconds())/1000.0,
				"response_bytes", c.Writer.Size(),
				"client_ip", c.ClientIP(),
			)
		}()
		c.Next()
	}
}

// SecurityHeaders adds the baseline hardening headers to every response and
// Cache-Control: no-store to private API areas (D92).
func SecurityHeaders(production bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", apiCSP)
		if production && isHTTPSRequest(c.Request) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if isPrivateAPIPath(c.Request.URL.Path) {
			h.Set("Cache-Control", "no-store")
		}
		c.Next()
	}
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

var privateAPIPrefixes = []string{
	"/api/v1/auth",
	"/api/v1/users",
	"/api/v1/addresses",
	"/api/v1/cart",
	"/api/v1/orders",
	"/api/v1/payments",
	"/api/v1/contact",
	"/api/v1/admin",
}

func isPrivateAPIPath(path string) bool {
	for _, prefix := range privateAPIPrefixes {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

// newCORS builds the exact-origin CORS middleware. Wildcards are rejected.
func newCORS(allowedOrigins []string) (gin.HandlerFunc, error) {
	allowed := make(map[string]string, len(allowedOrigins))
	for _, raw := range allowedOrigins {
		origin := strings.TrimSpace(raw)
		if origin == "" || strings.Contains(origin, "*") {
			return nil, fmt.Errorf("invalid CORS origin %q: exact origins only, wildcards are not allowed", raw)
		}
		allowed[strings.ToLower(origin)] = origin
	}
	if len(allowed) == 0 {
		return nil, fmt.Errorf("at least one CORS origin is required")
	}

	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Add("Vary", "Origin")

		origin := c.GetHeader("Origin")
		if origin == "" {
			c.Next()
			return
		}
		canonical, ok := allowed[strings.ToLower(origin)]
		if !ok {
			if isPreflight(c.Request) {
				response.Error(c, http.StatusForbidden, response.CodeForbidden, "origin not allowed")
				return
			}
			c.Next()
			return
		}

		h.Set("Access-Control-Allow-Origin", canonical)
		h.Set("Access-Control-Allow-Credentials", "true")
		if isPreflight(c.Request) {
			h.Add("Vary", "Access-Control-Request-Method")
			h.Add("Vary", "Access-Control-Request-Headers")
			h.Set("Access-Control-Allow-Methods", corsAllowMethods)
			h.Set("Access-Control-Allow-Headers", corsAllowHeaders)
			h.Set("Access-Control-Max-Age", corsMaxAgeSeconds)
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}, nil
}

func isPreflight(r *http.Request) bool {
	return r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
}

// BodyLimit rejects bodies whose declared size exceeds max and wraps request
// bodies with http.MaxBytesReader so larger streamed bodies cannot be read.
func BodyLimit(max int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if max <= 0 {
			c.Next()
			return
		}
		if c.Request.ContentLength > max {
			response.Error(c, http.StatusRequestEntityTooLarge, response.CodePayloadTooLarge, "request body too large")
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max)
		}
		c.Next()
	}
}

// Timeout bounds the request context lifetime by d. Handlers that honor the
// request context stop work when it expires.
func Timeout(d time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if d <= 0 {
			c.Next()
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), d)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
