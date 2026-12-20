package account

import (
	"fmt"
	"net/http"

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

// Error implements the error interface without leaking request secrets.
func (e *HTTPError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("http %d %s: %s", e.Status, e.Code, e.Message)
}

func validationError(details ...response.Detail) *HTTPError {
	return &HTTPError{
		Status:  http.StatusBadRequest,
		Code:    response.CodeValidationError,
		Message: "validation failed",
		Details: details,
	}
}

func fieldValidationError(field, issue string) *HTTPError {
	return validationError(response.Detail{Field: field, Issue: issue})
}

func atLeastOneFieldError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusBadRequest,
		Code:    response.CodeValidationError,
		Message: "at least one field is required",
	}
}

func incorrectPasswordError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusBadRequest,
		Code:    response.CodeValidationError,
		Message: "password is incorrect",
		Details: []response.Detail{{Field: "password", Issue: "is incorrect"}},
	}
}

func unauthenticatedError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusUnauthorized,
		Code:    response.CodeUnauthenticated,
		Message: "authentication required",
	}
}
