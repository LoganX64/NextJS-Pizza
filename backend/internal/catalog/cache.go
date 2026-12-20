package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// cacheControlValue is the public catalog cache policy (D46).
const cacheControlValue = "public, max-age=60, stale-while-revalidate=300"

// dataEnvelope is the single-object success envelope.
type dataEnvelope struct {
	Data any `json:"data"`
}

// listEnvelope is the list success envelope with pagination/count meta.
type listEnvelope struct {
	Data any `json:"data"`
	Meta any `json:"meta"`
}

type countMeta struct {
	Count int `json:"count"`
}

type pageMeta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

// writeCached marshals the payload once, derives a strong ETag from the
// catalog version plus the exact response bytes, and honors If-None-Match
// with an empty-body 304 (D46). Headers are set before the status is written.
func (h *Handler) writeCached(c *gin.Context, version int64, payload any) {
	body, err := marshalEnvelope(payload)
	if err != nil {
		h.logger().ErrorContext(c.Request.Context(), "catalog: unexpected error",
			"error_type", fmt.Sprintf("%T", err),
			"request_id", response.RequestID(c),
			"path", c.Request.URL.Path,
		)
		response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
		return
	}

	etag := etagFor(version, body)
	headers := c.Writer.Header()
	headers.Set("ETag", etag)
	headers.Set("Cache-Control", cacheControlValue)
	headers.Set("Content-Type", "application/json; charset=utf-8")

	if ifNoneMatchMatches(c.GetHeader("If-None-Match"), etag) {
		c.Status(http.StatusNotModified)
		c.Writer.WriteHeaderNow()
		return
	}

	c.Status(http.StatusOK)
	_, _ = c.Writer.Write(body)
}

// etagFor builds the strong quoted ETag: "<version>-<first 16 hex of
// sha256(version + ":" + body)>".
func etagFor(version int64, body []byte) string {
	prefix := strconv.FormatInt(version, 10) + ":"
	sum := sha256.Sum256(append([]byte(prefix), body...))
	return fmt.Sprintf("%q", fmt.Sprintf("%d-%s", version, hex.EncodeToString(sum[:8])))
}

// ifNoneMatchMatches reports whether an If-None-Match header value matches
// etag. Weak validators (W/ prefix), comma-separated lists, "*" and padding
// spaces are all tolerated.
func ifNoneMatchMatches(header, etag string) bool {
	if strings.TrimSpace(header) == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		token := strings.TrimSpace(part)
		token = strings.TrimSpace(strings.TrimPrefix(token, "W/"))
		if token == "*" || token == etag {
			return true
		}
	}
	return false
}
