package address

import (
	"fmt"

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

func addressNotFoundError() *HTTPError {
	return &HTTPError{Status: 404, Code: response.CodeNotFound, Message: "address not found"}
}

func maxAddressesError() *HTTPError {
	return &HTTPError{Status: 409, Code: response.CodeConflict, Message: "maximum of 5 addresses reached"}
}
