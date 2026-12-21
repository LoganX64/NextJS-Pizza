package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Handler exposes the M10 admin operations endpoints.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler builds a Handler around an admin service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, logger: slog.Default()}
	if svc != nil && svc.logger != nil {
		h.logger = svc.logger
	}
	return h
}

// DashboardStats handles GET /api/v1/admin/dashboard/stats.
func (h *Handler) DashboardStats(c *gin.Context) {
	stats, err := h.svc.DashboardStats(c.Request.Context(), strings.TrimSpace(c.Query("range")))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, stats)
}

// ListOrders handles GET /api/v1/admin/orders.
func (h *Handler) ListOrders(c *gin.Context) {
	page, pageDetails := parsePageQuery(c)
	limit, limitDetails := parseLimitQuery(c)
	details := append(pageDetails, limitDetails...)
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}
	items, meta, err := h.svc.ListOrders(c.Request.Context(), AdminOrderFilters{
		Status:        c.Query("status"),
		PaymentStatus: c.Query("paymentStatus"),
		Q:             c.Query("q"),
		FromDate:      c.Query("from"),
		ToDate:        c.Query("to"),
		Page:          page,
		Limit:         limit,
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

// GetOrder handles GET /api/v1/admin/orders/{id}.
func (h *Handler) GetOrder(c *gin.Context) {
	order, err := h.svc.GetOrder(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, order)
}

// UpdateOrderStatus handles PATCH /api/v1/admin/orders/{id}/status.
func (h *Handler) UpdateOrderStatus(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body OrderStatusUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	order, err := h.svc.UpdateOrderStatus(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, order)
}

// ListAuditLogs handles GET /api/v1/admin/audit-logs.
func (h *Handler) ListAuditLogs(c *gin.Context) {
	page, pageDetails := parsePageQuery(c)
	limit, limitDetails := parseLimitQuery(c)
	details := append(pageDetails, limitDetails...)
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}
	items, meta, err := h.svc.ListAuditLogs(c.Request.Context(), AuditLogFilters{
		ActorUserID: c.Query("actorUserId"),
		Action:      c.Query("action"),
		EntityType:  c.Query("entityType"),
		FromDate:    c.Query("from"),
		ToDate:      c.Query("to"),
		Page:        page,
		Limit:       limit,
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

// ListUsers handles GET /api/v1/admin/users.
func (h *Handler) ListUsers(c *gin.Context) {
	page, pageDetails := parsePageQuery(c)
	limit, limitDetails := parseLimitQuery(c)
	details := append(pageDetails, limitDetails...)

	var isBlocked *bool
	if raw := strings.TrimSpace(c.Query("isBlocked")); raw != "" {
		switch strings.ToLower(raw) {
		case "true":
			value := true
			isBlocked = &value
		case "false":
			value := false
			isBlocked = &value
		default:
			details = append(details, response.Detail{Field: "isBlocked", Issue: "must be a boolean"})
		}
	}
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}
	items, meta, err := h.svc.ListUsers(c.Request.Context(), AdminUserFilters{
		Q:         c.Query("q"),
		Role:      c.Query("role"),
		IsBlocked: isBlocked,
		Page:      page,
		Limit:     limit,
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

// GetUser handles GET /api/v1/admin/users/{id}.
func (h *Handler) GetUser(c *gin.Context) {
	user, err := h.svc.GetUser(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, user)
}

// UpdateUser handles PATCH /api/v1/admin/users/{id}.
func (h *Handler) UpdateUser(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body AdminUserUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	user, err := h.svc.UpdateUser(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, user)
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

// writeError maps service errors to the API error envelope. Unexpected errors
// are logged by type only; raw errors and PII never reach logs.
func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		response.Error(c, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details...)
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(c.Request.Context(), "admin: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", response.RequestID(c),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
