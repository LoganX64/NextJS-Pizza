package payments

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
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const idempotencyKeyField = "Idempotency-Key"

// Handler exposes the payment, webhook, refund and admin ledger HTTP endpoints.
// Customer routes require RequireAuth; admin routes require RequireAuth and
// RequireRole("admin"); the webhook route is public and signature-verified.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler builds a Handler around a payments service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, logger: slog.Default()}
	if svc != nil && svc.logger != nil {
		h.logger = svc.logger
	}
	return h
}

type createIntentBody struct {
	Provider string `json:"provider"`
}

type paymentStatusUpdateBody struct {
	PaymentStatus string `json:"paymentStatus"`
	Note          string `json:"note"`
}

// CreateIntent handles POST /api/v1/orders/{idOrNumber}/payments.
func (h *Handler) CreateIntent(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body createIntentBody
	if !decodeStrictBody(c, &body) {
		return
	}

	var details []response.Detail
	provider := strings.TrimSpace(body.Provider)
	switch {
	case provider == "":
		details = append(details, response.Detail{Field: "provider", Issue: "is required"})
	case provider != "mock":
		details = append(details, response.Detail{Field: "provider", Issue: "must be one of mock"})
	}

	var key *string
	if raw := c.GetHeader("Idempotency-Key"); strings.TrimSpace(raw) != "" {
		trimmed := strings.TrimSpace(raw)
		if utf8.RuneCountInString(trimmed) > maxIdempotencyKeyLen {
			details = append(details, response.Detail{
				Field: idempotencyKeyField,
				Issue: "must be at most 255 characters",
			})
		} else {
			key = &trimmed
		}
	}
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}

	intent, err := h.svc.CreateIntent(c.Request.Context(), userID, c.Param("idOrNumber"), provider, key)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, intent)
}

// Verify handles POST /api/v1/orders/{idOrNumber}/payments/verify.
func (h *Handler) Verify(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body VerifyRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	providerOrderID := strings.TrimSpace(body.ProviderOrderID)
	providerPaymentID := strings.TrimSpace(body.ProviderPaymentID)
	signature := strings.TrimSpace(body.Signature)

	var details []response.Detail
	if providerOrderID == "" {
		details = append(details, response.Detail{Field: "providerOrderId", Issue: "is required"})
	}
	if providerPaymentID == "" {
		details = append(details, response.Detail{Field: "providerPaymentId", Issue: "is required"})
	}
	if signature == "" {
		details = append(details, response.Detail{Field: "signature", Issue: "is required"})
	}
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}

	result, err := h.svc.Verify(c.Request.Context(), userID, c.Param("idOrNumber"), VerifyRequest{
		ProviderOrderID:   providerOrderID,
		ProviderPaymentID: providerPaymentID,
		Signature:         signature,
	})
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, result)
}

// ListOrderPayments handles GET /api/v1/orders/{idOrNumber}/payments.
func (h *Handler) ListOrderPayments(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	items, err := h.svc.ListOrderPayments(c.Request.Context(), userID, c.Param("idOrNumber"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	if items == nil {
		items = make([]orders.Payment, 0)
	}
	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{"count": len(items)},
	})
}

// Webhook handles POST /api/v1/payments/webhook/{provider}. The raw body is
// read unmodified because the HMAC signature is verified over the exact bytes.
func (h *Handler) Webhook(c *gin.Context) {
	var (
		rawBody []byte
		err     error
	)
	if c.Request.Body != nil {
		rawBody, err = io.ReadAll(c.Request.Body)
		if err != nil {
			writeError(c, h.logger, badRequestError("invalid webhook payload"))
			return
		}
	}
	signature := c.GetHeader("X-Webhook-Signature")
	if err := h.svc.HandleWebhook(c.Request.Context(), c.Param("provider"), rawBody, signature); err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"received": true})
}

// CreateAdminRefund handles POST /api/v1/admin/orders/{id}/refunds.
func (h *Handler) CreateAdminRefund(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body AdminRefundRequest
	if !decodeStrictBody(c, &body) {
		return
	}

	var details []response.Detail
	if body.AmountPaise != nil && *body.AmountPaise <= 0 {
		details = append(details, response.Detail{Field: "amountPaise", Issue: "must be greater than 0"})
	}
	var reason *string
	if body.Reason != nil {
		trimmed := strings.TrimSpace(*body.Reason)
		switch {
		case trimmed == "":
			reason = nil
		case utf8.RuneCountInString(trimmed) > maxReasonLen:
			details = append(details, response.Detail{Field: "reason", Issue: "must be at most 500 characters"})
		default:
			reason = &trimmed
		}
	}
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}

	refund, err := h.svc.CreateAdminRefund(c.Request.Context(), adminID, c.Param("id"), AdminRefundRequest{
		AmountPaise: body.AmountPaise,
		Reason:      reason,
	})
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, refund)
}

// UpdateAdminPaymentStatus handles PATCH /api/v1/admin/orders/{id}/payment-status.
func (h *Handler) UpdateAdminPaymentStatus(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body paymentStatusUpdateBody
	if !decodeStrictBody(c, &body) {
		return
	}

	var details []response.Detail
	paymentStatus := strings.TrimSpace(body.PaymentStatus)
	switch {
	case paymentStatus == "":
		details = append(details, response.Detail{Field: "paymentStatus", Issue: "is required"})
	case !isValidAdminPaymentStatus(paymentStatus):
		details = append(details, response.Detail{
			Field: "paymentStatus",
			Issue: "must be one of pending, authorized, paid, failed, refunded, partially_refunded",
		})
	}
	note := strings.TrimSpace(body.Note)
	switch {
	case note == "":
		details = append(details, response.Detail{Field: "note", Issue: "is required"})
	case utf8.RuneCountInString(note) > maxReasonLen:
		details = append(details, response.Detail{Field: "note", Issue: "must be at most 500 characters"})
	}
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}

	order, err := h.svc.UpdateAdminPaymentStatus(c.Request.Context(), adminID, c.Param("id"), paymentStatus, note)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, order)
}

// ListAdminPayments handles GET /api/v1/admin/payments.
func (h *Handler) ListAdminPayments(c *gin.Context) {
	var details []response.Detail

	status := strings.TrimSpace(c.Query("status"))
	if status != "" && !isValidPaymentLedgerStatus(status) {
		details = append(details, response.Detail{
			Field: "status",
			Issue: "must be one of created, authorized, captured, failed, refunded, partially_refunded",
		})
	}
	provider := strings.TrimSpace(c.Query("provider"))
	if provider != "" && provider != "mock" {
		details = append(details, response.Detail{Field: "provider", Issue: "must be one of mock"})
	}

	from := strings.TrimSpace(c.Query("from"))
	to := strings.TrimSpace(c.Query("to"))
	var (
		fromTime time.Time
		toTime   time.Time
		fromOK   bool
		toOK     bool
	)
	if from != "" {
		if parsed, ok := parseDateOnly(from); ok {
			fromTime = parsed
			fromOK = true
		} else {
			details = append(details, response.Detail{Field: "from", Issue: "must be a date (YYYY-MM-DD)"})
		}
	}
	if to != "" {
		if parsed, ok := parseDateOnly(to); ok {
			toTime = parsed
			toOK = true
		} else {
			details = append(details, response.Detail{Field: "to", Issue: "must be a date (YYYY-MM-DD)"})
		}
	}
	if fromOK && toOK && fromTime.After(toTime) {
		details = append(details, response.Detail{Field: "from", Issue: "must not be after to"})
	}

	page, pageDetails := parsePageQuery(c)
	limit, limitDetails := parseLimitQuery(c)
	details = append(details, pageDetails...)
	details = append(details, limitDetails...)
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}

	items, total, err := h.svc.ListAdminPayments(c.Request.Context(), AdminPaymentFilters{
		Status:   status,
		Provider: provider,
		FromDate: from,
		ToDate:   to,
		Page:     page,
		Limit:    limit,
	})
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{"count": total},
	})
}

// ListAdminRefunds handles GET /api/v1/admin/refunds.
func (h *Handler) ListAdminRefunds(c *gin.Context) {
	var details []response.Detail

	status := strings.TrimSpace(c.Query("status"))
	switch status {
	case "", "pending", "processed", "failed":
	default:
		details = append(details, response.Detail{
			Field: "status",
			Issue: "must be one of pending, processed, failed",
		})
	}

	page, pageDetails := parsePageQuery(c)
	limit, limitDetails := parseLimitQuery(c)
	details = append(details, pageDetails...)
	details = append(details, limitDetails...)
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}

	items, meta, err := h.svc.ListAdminRefunds(c.Request.Context(), AdminRefundFilters{
		Status: status,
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

// parsePageQuery parses the optional page query parameter (default 1).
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

// parseLimitQuery parses the optional limit query parameter (default 20,
// allowed 1..100).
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

// --- Helpers ----------------------------------------------------------------

func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return uuid.Nil, false
	}
	return userID, true
}

// decodeStrictBody reads a required JSON object body, rejecting empty bodies,
// non-object values, malformed JSON, unknown fields and trailing tokens. Any
// failure writes the generic 400 invalid request body error and returns false.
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
	logger.ErrorContext(c.Request.Context(), "payments: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", response.RequestID(c),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
