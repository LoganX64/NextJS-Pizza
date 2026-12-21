package payments

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// HTTPError is a payments domain error that maps directly to an API error
// response. Handlers translate it into the standard error envelope.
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

// validationError builds a 400 VALIDATION_ERROR with field-level details.
func validationError(details ...response.Detail) *HTTPError {
	return &HTTPError{
		Status:  http.StatusBadRequest,
		Code:    response.CodeValidationError,
		Message: "validation failed",
		Details: details,
	}
}

// fieldValidationError builds a 400 VALIDATION_ERROR with one field detail.
func fieldValidationError(field, issue string) *HTTPError {
	return validationError(response.Detail{Field: field, Issue: issue})
}

// badRequestError builds a 400 VALIDATION_ERROR without field details. It is
// used for webhook and body errors that are not tied to a request field.
func badRequestError(message string) *HTTPError {
	return &HTTPError{
		Status:  http.StatusBadRequest,
		Code:    response.CodeValidationError,
		Message: message,
	}
}

// orderNotFoundError builds the shared 404 for unknown, malformed or foreign
// order references and for unpaid customer-only orders on admin routes.
func orderNotFoundError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusNotFound,
		Code:    response.CodeNotFound,
		Message: "order not found",
	}
}

// invalidStateError builds a 422 INVALID_STATE with the contract message.
func invalidStateError(message string) *HTTPError {
	return &HTTPError{
		Status:  http.StatusUnprocessableEntity,
		Code:    response.CodeInvalidState,
		Message: message,
	}
}

// internalServerError builds the generic 500 envelope. The underlying error is
// logged by type and scope only, never returned or attached.
func internalServerError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusInternalServerError,
		Code:    response.CodeInternalError,
		Message: "internal server error",
	}
}

// isHTTPError reports whether err is already a domain HTTPError.
func isHTTPError(err error) bool {
	var httpErr *HTTPError
	return errors.As(err, &httpErr)
}
