package account

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Handler exposes the customer account HTTP endpoints.
type Handler struct {
	svc *Service
}

// NewHandler builds a Handler around an account service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) logger() *slog.Logger {
	if h != nil && h.svc != nil && h.svc.logger != nil {
		return h.svc.logger
	}
	return slog.Default()
}

// GetMe handles GET /api/v1/users/me.
func (h *Handler) GetMe(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		writeUnauthenticated(c)
		return
	}
	user, err := h.svc.GetProfile(c.Request.Context(), userID)
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	response.OK(c, user)
}

// UpdateMe handles PATCH /api/v1/users/me.
func (h *Handler) UpdateMe(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		writeUnauthenticated(c)
		return
	}
	var body UpdateProfileInput
	if err := decodeJSON(c, &body); err != nil {
		writeError(c, h.logger(), err)
		return
	}
	user, err := h.svc.UpdateProfile(c.Request.Context(), userID, body)
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	response.OK(c, user)
}

// UpdatePreferences handles PATCH /api/v1/users/me/preferences.
func (h *Handler) UpdatePreferences(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		writeUnauthenticated(c)
		return
	}
	var body PreferencesInput
	if err := decodeJSON(c, &body); err != nil {
		writeError(c, h.logger(), err)
		return
	}
	user, err := h.svc.UpdatePreferences(c.Request.Context(), userID, body)
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	response.OK(c, user)
}

// DeleteMe handles DELETE /api/v1/users/me.
func (h *Handler) DeleteMe(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		writeUnauthenticated(c)
		return
	}
	var body DeleteAccountInput
	if err := decodeJSON(c, &body); err != nil {
		writeError(c, h.logger(), err)
		return
	}
	if err := h.svc.DeleteAccount(c.Request.Context(), userID, body); err != nil {
		writeError(c, h.logger(), err)
		return
	}
	if h.svc != nil {
		auth.ClearRefreshCookie(c, h.svc.cfg)
	}
	response.NoContent(c)
}

// decodeJSON decodes exactly one strict JSON object from the request body.
// Empty bodies, malformed JSON, trailing values and unknown fields are
// rejected with a validation error.
func decodeJSON(c *gin.Context, dst any) *HTTPError {
	if c.Request == nil || c.Request.Body == nil {
		return invalidBodyError()
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return decodeBodyError(err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return invalidBodyError()
	}
	return nil
}

func decodeBodyError(err error) *HTTPError {
	const unknownFieldPrefix = "json: unknown field "
	if raw, ok := strings.CutPrefix(err.Error(), unknownFieldPrefix); ok {
		if field := strings.Trim(raw, "\""); field != "" {
			return &HTTPError{
				Status:  http.StatusBadRequest,
				Code:    response.CodeValidationError,
				Message: "invalid request body",
				Details: []response.Detail{{Field: field, Issue: "is not allowed"}},
			}
		}
	}
	return invalidBodyError()
}

func invalidBodyError() *HTTPError {
	return &HTTPError{
		Status:  http.StatusBadRequest,
		Code:    response.CodeValidationError,
		Message: "invalid request body",
	}
}

func writeUnauthenticated(c *gin.Context) {
	response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
}

// writeError maps service errors to the API error envelope. Unexpected errors
// are logged by type only; raw errors, bodies, tokens and PII never reach logs.
func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		response.Error(c, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details...)
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(c.Request.Context(), "account: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", c.GetString(response.RequestIDContextKey),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
