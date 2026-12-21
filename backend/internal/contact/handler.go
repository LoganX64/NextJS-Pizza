package contact

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Handler exposes the public contact form and admin contact inbox endpoints.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler builds a Handler around a contact service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, logger: slog.Default()}
	if svc != nil && svc.logger != nil {
		h.logger = svc.logger
	}
	return h
}

// Submit handles POST /api/v1/contact.
func (h *Handler) Submit(c *gin.Context) {
	var body ContactCreateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	var ip *netip.Addr
	if parsed, err := netip.ParseAddr(strings.TrimSpace(c.ClientIP())); err == nil {
		ip = &parsed
	}
	result, err := h.svc.Submit(c.Request.Context(), body, ip)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, result)
}

// List handles GET /api/v1/admin/contact-messages.
func (h *Handler) List(c *gin.Context) {
	page, pageDetails := parsePageQuery(c)
	limit, limitDetails := parseLimitQuery(c)
	details := append(pageDetails, limitDetails...)
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}
	items, meta, err := h.svc.List(c.Request.Context(), ContactFilters{
		Status: strings.TrimSpace(c.Query("status")),
		Q:      strings.TrimSpace(c.Query("q")),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": meta,
	})
}

// Get handles GET /api/v1/admin/contact-messages/:id.
func (h *Handler) Get(c *gin.Context) {
	message, err := h.svc.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, message)
}

// Update handles PATCH /api/v1/admin/contact-messages/:id.
func (h *Handler) Update(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ContactMessageUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	message, err := h.svc.Update(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, message)
}

// Reply handles POST /api/v1/admin/contact-messages/:id/reply.
func (h *Handler) Reply(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ContactReplyRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	message, err := h.svc.Reply(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, message)
}

func parsePageQuery(c *gin.Context) (int, []response.Detail) {
	page := 1
	raw := strings.TrimSpace(c.Query("page"))
	if raw == "" {
		return page, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return page, []response.Detail{{Field: "page", Issue: "must be an integer"}}
	}
	page = parsed
	if page < 1 {
		return page, []response.Detail{{Field: "page", Issue: "must be at least 1"}}
	}
	return page, nil
}

func parseLimitQuery(c *gin.Context) (int, []response.Detail) {
	limit := defaultListLimit
	raw := strings.TrimSpace(c.Query("limit"))
	if raw == "" {
		return limit, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return limit, []response.Detail{{Field: "limit", Issue: "must be an integer"}}
	}
	limit = parsed
	if limit < 1 || limit > maxListLimit {
		return limit, []response.Detail{{Field: "limit", Issue: "must be between 1 and 100"}}
	}
	return limit, nil
}

func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return uuid.Nil, false
	}
	return userID, true
}

// decodeStrictBody reads a required JSON object body, rejecting empty bodies,
// non-object values, malformed JSON, unknown fields and trailing tokens.
func decodeStrictBody(c *gin.Context, dst any) bool {
	if c.Request.Body == nil {
		writeDecodeError(c)
		return false
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		writeDecodeError(c)
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		writeDecodeError(c)
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeDecodeError(c)
		return false
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeDecodeError(c)
		return false
	}
	return true
}

func writeDecodeError(c *gin.Context) {
	response.Error(c, http.StatusBadRequest, response.CodeValidationError, "invalid request body")
}

func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		response.Error(c, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details...)
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(c.Request.Context(), "contact: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", response.RequestID(c),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
