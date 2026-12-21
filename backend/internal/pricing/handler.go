package pricing

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// ItemRequest is the JSON request shape of one quote/cart line. It deliberately
// has no price fields: any client-supplied price is rejected as an unknown
// field. Cart add-item requests use the same shape.
type ItemRequest struct {
	ProductID  string   `json:"productId"`
	Size       *string  `json:"size"`
	Crust      *string  `json:"crust"`
	ToppingIDs []string `json:"toppingIds"`
	Quantity   int      `json:"quantity"`
}

// LineInput converts the wire item into an engine line input.
func (r ItemRequest) LineInput() LineInput {
	return LineInput(r)
}

// QuoteAddress is the optional, informational address hint accepted by the
// quote endpoint. It never affects pricing in the current contract.
type QuoteAddress struct {
	PostalCode *string `json:"postalCode"`
	City       *string `json:"city"`
}

// QuoteRequest is the JSON body of POST /api/v1/pricing/quote. CouponCode and
// Address are accepted for forward compatibility and ignored for pricing.
type QuoteRequest struct {
	Items      []ItemRequest `json:"items"`
	CouponCode *string       `json:"couponCode"`
	Address    *QuoteAddress `json:"address"`
}

// LineInputs converts the request items into engine inputs in request order.
func (r QuoteRequest) LineInputs() []LineInput {
	items := make([]LineInput, 0, len(r.Items))
	for _, item := range r.Items {
		items = append(items, item.LineInput())
	}
	return items
}

// Handler exposes the public pricing HTTP endpoints. The quote route is
// unauthenticated by design; RequireAuth must not wrap it.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler builds a Handler around a pricing service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc}
	if svc != nil && svc.logger != nil {
		h.logger = svc.logger
	} else {
		h.logger = slog.Default()
	}
	return h
}

// Quote handles POST /api/v1/pricing/quote.
func (h *Handler) Quote(c *gin.Context) {
	var body QuoteRequest
	if err := DecodeJSON(c, &body); err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeValidationError, "invalid request body")
		return
	}
	quote, err := h.svc.Quote(c.Request.Context(), body.LineInputs())
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, quote)
}

// DecodeJSON strictly decodes exactly one JSON value from the request body,
// rejecting empty bodies, malformed JSON, unknown fields and trailing values.
// It matches the strict decoding used by other write endpoints.
func DecodeJSON(c *gin.Context, dst any) error {
	if c.Request.Body == nil {
		return errors.New("empty request body")
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("unexpected trailing JSON value")
		}
		return err
	}
	return nil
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
	logger.ErrorContext(c.Request.Context(), "pricing: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", response.RequestID(c),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
