package contact

import (
	"fmt"
	"net/http"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// HTTPError is a contact domain error that maps directly to an API error
// response.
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
		Status:  http.StatusBadRequest,
		Code:    response.CodeValidationError,
		Message: "validation failed",
		Details: details,
	}
}

func fieldValidationError(field, issue string) *HTTPError {
	return validationError(response.Detail{Field: field, Issue: issue})
}

func contactNotFoundError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusNotFound,
		Code:    response.CodeNotFound,
		Message: "contact message not found",
	}
}

func internalServerError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusInternalServerError,
		Code:    response.CodeInternalError,
		Message: "internal server error",
	}
}
