// Package response provides the JSON response helpers and error codes used by
// every API handler.
package response

import "github.com/gin-gonic/gin"

// Request ID header and gin context key shared by middleware and helpers.
const (
	RequestIDHeader     = "X-Request-ID"
	RequestIDContextKey = "request_id"
)

// Error codes from the API contract (backend/docs/openapi.yaml).
const (
	CodeValidationError        = "VALIDATION_ERROR"
	CodeUnauthenticated        = "UNAUTHENTICATED"
	CodeEmailNotVerified       = "EMAIL_NOT_VERIFIED"
	CodeInvalidCode            = "INVALID_CODE"
	CodeForbidden              = "FORBIDDEN"
	CodeNotFound               = "NOT_FOUND"
	CodeConflict               = "CONFLICT"
	CodeProductUnavailable     = "PRODUCT_UNAVAILABLE"
	CodePriceChanged           = "PRICE_CHANGED"
	CodeMinOrderNotMet         = "MIN_ORDER_NOT_MET"
	CodeDeliveryNotServiceable = "DELIVERY_AREA_NOT_SERVICEABLE"
	CodeInvalidState           = "INVALID_STATE"
	CodeRateLimited            = "RATE_LIMITED"
	CodeTokenReused            = "TOKEN_REUSED"
	CodeInternalError          = "INTERNAL_ERROR"
	CodeServiceUnavailable     = "SERVICE_UNAVAILABLE"
	CodeMethodNotAllowed       = "METHOD_NOT_ALLOWED"
	CodePayloadTooLarge        = "PAYLOAD_TOO_LARGE"
)

// Detail describes a single field-level validation issue.
type Detail struct {
	Field string `json:"field"`
	Issue string `json:"issue"`
}

// ErrorBody is the inner error object from the API contract.
type ErrorBody struct {
	Code      string   `json:"code"`
	Message   string   `json:"message"`
	Details   []Detail `json:"details,omitempty"`
	RequestID string   `json:"requestId,omitempty"`
}

// ErrorResponse is the error envelope returned by every failing endpoint.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

// OK writes 200 with the standard {"data": ...} envelope.
func OK(c *gin.Context, data any) {
	c.JSON(200, gin.H{"data": data})
}

// Created writes 201 with the standard {"data": ...} envelope.
func Created(c *gin.Context, data any) {
	c.JSON(201, gin.H{"data": data})
}

// Accepted writes 202 with the standard {"data": ...} envelope.
func Accepted(c *gin.Context, data any) {
	c.JSON(202, gin.H{"data": data})
}

// NoContent writes 204 without a body.
func NoContent(c *gin.Context) {
	c.Status(204)
	c.Writer.WriteHeaderNow()
}

// Error writes an error envelope and aborts the remaining handler chain.
// Optional variadic details provide field-level validation issues.
func Error(c *gin.Context, status int, code, message string, details ...Detail) {
	body := ErrorBody{
		Code:      code,
		Message:   message,
		RequestID: RequestID(c),
	}
	if len(details) > 0 {
		body.Details = details
	}
	c.AbortWithStatusJSON(status, ErrorResponse{Error: body})
}

// RequestID returns the current request ID from the gin context, falling back
// to the response header when middleware has not populated the context.
func RequestID(c *gin.Context) string {
	if id := c.GetString(RequestIDContextKey); id != "" {
		return id
	}
	return c.Writer.Header().Get(RequestIDHeader)
}
