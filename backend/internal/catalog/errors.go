package catalog

import (
	"fmt"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// HTTPError is a domain error that maps directly to an API error envelope.
type HTTPError struct {
	Status  int
	Code    string
	Message string
	Details []response.Detail
}

// Error implements error without exposing request data.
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

func productNotFoundError() *HTTPError {
	return &HTTPError{
		Status:  404,
		Code:    response.CodeNotFound,
		Message: "product not found",
	}
}
