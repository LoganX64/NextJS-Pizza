package orders

import (
	"errors"
	"fmt"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/cart"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// HTTPError is a domain error that maps directly to an API error response.
// Handlers translate it into the standard error envelope.
type HTTPError struct {
	Status  int
	Code    string
	Message string
	Details []response.Detail
}

// Error implements the error interface without leaking request data.
func (e *HTTPError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("http %d %s: %s", e.Status, e.Code, e.Message)
}

func validationError(details ...response.Detail) *HTTPError {
	return &HTTPError{
		Status:  400,
		Code:    response.CodeValidationError,
		Message: "validation failed",
		Details: details,
	}
}

func fieldValidationError(field, issue string) *HTTPError {
	return validationError(response.Detail{Field: field, Issue: issue})
}

func unauthenticatedError(message string) *HTTPError {
	return &HTTPError{Status: 401, Code: response.CodeUnauthenticated, Message: message}
}

func orderNotFoundError() *HTTPError {
	return &HTTPError{Status: 404, Code: response.CodeNotFound, Message: "order not found"}
}

func addressNotFoundError() *HTTPError {
	return &HTTPError{Status: 404, Code: response.CodeNotFound, Message: "address not found"}
}

func invalidStateError() *HTTPError {
	return &HTTPError{
		Status:  422,
		Code:    response.CodeInvalidState,
		Message: "order cannot be cancelled in its current state", //nolint:misspell // API contract uses British spelling
	}
}

func serviceUnavailableError(message string) *HTTPError {
	return &HTTPError{Status: 503, Code: response.CodeServiceUnavailable, Message: message}
}

func productUnavailableError(lines []pricing.Line) *HTTPError {
	details := make([]response.Detail, 0, len(lines))
	message := "one or more items are unavailable"
	first := true
	for i, line := range lines {
		if line.IsAvailable {
			continue
		}
		reason := pricing.UnavailableProduct
		if line.UnavailableReason != nil {
			reason = *line.UnavailableReason
		}
		if first {
			message = reason.Message()
			first = false
		}
		details = append(details, response.Detail{
			Field: fmt.Sprintf("items[%d]", i),
			Issue: reason.Message(),
		})
	}
	return &HTTPError{
		Status:  409,
		Code:    response.CodeProductUnavailable,
		Message: message,
		Details: details,
	}
}

func minOrderNotMetError() *HTTPError {
	return &HTTPError{
		Status:  422,
		Code:    response.CodeMinOrderNotMet,
		Message: "minimum order value not met",
	}
}

// mapCartError translates a cart domain error into the orders error envelope
// shape. Unknown errors are returned unchanged so callers can log them without
// leaking details.
func mapCartError(err error) error {
	var cartErr *cart.HTTPError
	if errors.As(err, &cartErr) {
		return &HTTPError{
			Status:  cartErr.Status,
			Code:    cartErr.Code,
			Message: cartErr.Message,
			Details: cartErr.Details,
		}
	}
	return err
}
