package orders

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

	"github.com/LoganX64/NextJS-Pizza/backend/internal/address"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// OrderRequest is the JSON body of POST /api/v1/orders. AddressID and
// DeliveryAddress are mutually exclusive; exactly one must be provided.
// CouponCode is accepted for forward compatibility and ignored for pricing.
type OrderRequest struct {
	Items               []pricing.ItemRequest `json:"items"`
	AddressID           *string               `json:"addressId"`
	DeliveryAddress     *address.AddressInput `json:"deliveryAddress"`
	PaymentMethod       string                `json:"paymentMethod"`
	SpecialInstructions *string               `json:"specialInstructions"`
	CouponCode          *string               `json:"couponCode"`
}

// CancelOrderRequest is the optional JSON body of
// POST /api/v1/orders/{idOrNumber}/cancel.
type CancelOrderRequest struct {
	Reason *string `json:"reason"`
}

// Handler exposes the authenticated order HTTP endpoints. RequireAuth must run
// before these handlers.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler builds a Handler around an orders service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, logger: slog.Default()}
	if svc != nil && svc.logger != nil {
		h.logger = svc.logger
	}
	return h
}

// Checkout handles POST /api/v1/orders.
func (h *Handler) Checkout(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body OrderRequest
	if err := pricing.DecodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	key, keyErr := idempotencyKeyHeader(c)
	if keyErr != nil {
		writeError(c, h.logger, keyErr)
		return
	}
	result, err := h.svc.Checkout(c.Request.Context(), userID, body, key)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, result)
}

// List handles GET /api/v1/orders.
func (h *Handler) List(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	status, page, limit, parseErr := parseListQuery(c)
	if parseErr != nil {
		writeError(c, h.logger, parseErr)
		return
	}
	list, err := h.svc.List(c.Request.Context(), userID, status, page, limit)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": list.Items,
		"meta": list.Meta,
	})
}

// Active handles GET /api/v1/orders/active.
func (h *Handler) Active(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	order, err := h.svc.Active(c.Request.Context(), userID)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	if order == nil {
		c.JSON(http.StatusOK, gin.H{"data": nil})
		return
	}
	response.OK(c, order)
}

// Get handles GET /api/v1/orders/{idOrNumber}.
func (h *Handler) Get(c *gin.Context) {
	userID, role, ok := currentUser(c)
	if !ok {
		return
	}
	order, err := h.svc.Get(c.Request.Context(), userID, role, c.Param("idOrNumber"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, order)
}

// Tracking handles GET /api/v1/orders/{idOrNumber}/tracking.
func (h *Handler) Tracking(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	tracking, err := h.svc.Tracking(c.Request.Context(), userID, c.Param("idOrNumber"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, tracking)
}

// Cancel handles POST /api/v1/orders/{idOrNumber}/cancel with an optional JSON
// body. An empty or whitespace-only body is treated as no reason.
func (h *Handler) Cancel(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	body, ok := decodeCancelBody(c)
	if !ok {
		return
	}
	reason, reasonErr := normalizeCancellationReason(body.Reason)
	if reasonErr != nil {
		writeError(c, h.logger, reasonErr)
		return
	}
	order, err := h.svc.Cancel(c.Request.Context(), userID, c.Param("idOrNumber"), reason)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, order)
}

// Reorder handles POST /api/v1/orders/{idOrNumber}/reorder.
func (h *Handler) Reorder(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	cart, err := h.svc.Reorder(c.Request.Context(), userID, c.Param("idOrNumber"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, cart)
}

// decodeCancelBody parses the optional cancel body. Empty or whitespace-only
// input yields an empty request; non-empty input must be a strict JSON object
// with no unknown fields or trailing values.
func decodeCancelBody(c *gin.Context) (CancelOrderRequest, bool) {
	if c.Request.Body == nil {
		return CancelOrderRequest{}, true
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		writeDecodeError(c)
		return CancelOrderRequest{}, false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return CancelOrderRequest{}, true
	}
	if trimmed[0] != '{' {
		writeDecodeError(c)
		return CancelOrderRequest{}, false
	}
	var body CancelOrderRequest
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeDecodeError(c)
		return CancelOrderRequest{}, false
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeDecodeError(c)
		return CancelOrderRequest{}, false
	}
	return body, true
}

func parseListQuery(c *gin.Context) (string, int, int, *HTTPError) {
	var details []response.Detail

	status := c.Query("status")
	if strings.TrimSpace(status) == "" {
		status = "all"
	}

	page := 1
	pageValid := true
	if raw := strings.TrimSpace(c.Query("page")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			pageValid = false
			details = append(details, response.Detail{Field: "page", Issue: "must be an integer"})
		} else {
			page = parsed
		}
	}

	limit := defaultListLimit
	limitValid := true
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			limitValid = false
			details = append(details, response.Detail{Field: "limit", Issue: "must be an integer"})
		} else {
			limit = parsed
		}
	}

	validationPage := page
	if !pageValid {
		validationPage = 1
	}
	validationLimit := limit
	if !limitValid {
		validationLimit = defaultListLimit
	}
	normalizedStatus, validationErr := validateListRequest(status, validationPage, validationLimit)
	if validationErr != nil {
		details = append(details, validationErr.Details...)
	}
	if len(details) > 0 {
		return "", 0, 0, validationError(details...)
	}
	return normalizedStatus, page, limit, nil
}

func idempotencyKeyHeader(c *gin.Context) (*string, *HTTPError) {
	raw := c.GetHeader("Idempotency-Key")
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	return normalizeIdempotencyKey(raw)
}

func currentUser(c *gin.Context) (uuid.UUID, string, bool) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return uuid.Nil, "", false
	}
	userID, err := uuid.Parse(user.ID)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return uuid.Nil, "", false
	}
	return userID, user.Role, true
}

func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return uuid.Nil, false
	}
	return userID, true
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
	logger.ErrorContext(c.Request.Context(), "orders: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", response.RequestID(c),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
