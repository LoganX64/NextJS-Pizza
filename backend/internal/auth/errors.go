package auth

import (
	"fmt"
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// HTTPError is a domain error that maps directly to an API error response.
// Handlers translate it into the standard error envelope.
type HTTPError struct {
	Status     int
	Code       string
	Message    string
	Details    []response.Detail
	RetryAfter time.Duration
}

// Error implements the error interface without leaking request secrets.
func (e *HTTPError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("http %d %s: %s", e.Status, e.Code, e.Message)
}
