package cart

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Handler exposes the authenticated cart HTTP endpoints. RequireAuth and the
// per-user rate limit must run before these handlers.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler builds a Handler around a cart service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, logger: slog.Default()}
	if svc != nil && svc.logger != nil {
		h.logger = svc.logger
	}
	return h
}

// Get handles GET /api/v1/cart.
func (h *Handler) Get(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	cart, err := h.svc.Get(c.Request.Context(), userID)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, cart)
}

// AddItem handles POST /api/v1/cart/items.
func (h *Handler) AddItem(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body CartAddRequest
	if err := pricing.DecodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	cart, err := h.svc.AddItem(c.Request.Context(), userID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, cart)
}

// UpdateItem handles PATCH /api/v1/cart/items/:itemId.
func (h *Handler) UpdateItem(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	itemID, ok := itemIDParam(c)
	if !ok {
		return
	}
	var body CartUpdateRequest
	if err := pricing.DecodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	cart, err := h.svc.UpdateItem(c.Request.Context(), userID, itemID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, cart)
}

// RemoveItem handles DELETE /api/v1/cart/items/:itemId.
func (h *Handler) RemoveItem(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	itemID, ok := itemIDParam(c)
	if !ok {
		return
	}
	cart, err := h.svc.RemoveItem(c.Request.Context(), userID, itemID)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, cart)
}

// Clear handles DELETE /api/v1/cart.
func (h *Handler) Clear(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	if err := h.svc.Clear(c.Request.Context(), userID); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return uuid.Nil, false
	}
	return userID, true
}

// itemIDParam parses the :itemId path parameter. A malformed UUID is treated as
// an unknown line so malformed, foreign and unknown IDs all return 404.
func itemIDParam(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("itemId"))
	if err != nil {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "cart item not found")
		return uuid.Nil, false
	}
	return id, true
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
	logger.ErrorContext(c.Request.Context(), "cart: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", response.RequestID(c),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
