package admin

import (
	"fmt"
	"net/http"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// HTTPError is an admin domain error that maps directly to an API error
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

func orderNotFoundError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusNotFound,
		Code:    response.CodeNotFound,
		Message: "order not found",
	}
}

func userNotFoundError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusNotFound,
		Code:    response.CodeNotFound,
		Message: "user not found",
	}
}

func invalidStateError(message string) *HTTPError {
	return &HTTPError{
		Status:  http.StatusUnprocessableEntity,
		Code:    response.CodeInvalidState,
		Message: message,
	}
}

func notFoundError(message string) *HTTPError {
	return &HTTPError{
		Status:  http.StatusNotFound,
		Code:    response.CodeNotFound,
		Message: message,
	}
}

func conflictError(message string) *HTTPError {
	return &HTTPError{
		Status:  http.StatusConflict,
		Code:    response.CodeConflict,
		Message: message,
	}
}

func categoryNotFoundError() *HTTPError {
	return notFoundError("category not found")
}

func productNotFoundError() *HTTPError {
	return notFoundError("product not found")
}

func toppingNotFoundError() *HTTPError {
	return notFoundError("topping not found")
}

func internalServerError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusInternalServerError,
		Code:    response.CodeInternalError,
		Message: "internal server error",
	}
}
