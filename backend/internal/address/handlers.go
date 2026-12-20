package address

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Handler exposes the address book HTTP endpoints. RequireAuth must run before
// these handlers.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler builds a Handler around an address service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, logger: slog.Default()}
	if svc != nil && svc.logger != nil {
		h.logger = svc.logger
	}
	return h
}

// List handles GET /addresses.
func (h *Handler) List(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	dtos, err := h.svc.List(c.Request.Context(), userID)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": dtos,
		"meta": gin.H{"count": len(dtos)},
	})
}

// Create handles POST /addresses.
func (h *Handler) Create(c *gin.Context) {
	var body AddressInput
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	dto, err := h.svc.Create(c.Request.Context(), userID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, dto)
}

// Get handles GET /addresses/:id.
func (h *Handler) Get(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	addressID, ok := addressIDParam(c)
	if !ok {
		return
	}
	dto, err := h.svc.Get(c.Request.Context(), userID, addressID)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, dto)
}

// Update handles PATCH /addresses/:id.
func (h *Handler) Update(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	addressID, ok := addressIDParam(c)
	if !ok {
		return
	}
	var body AddressUpdateRequest
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	dto, err := h.svc.Update(c.Request.Context(), userID, addressID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, dto)
}

// Delete handles DELETE /addresses/:id.
func (h *Handler) Delete(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	addressID, ok := addressIDParam(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), userID, addressID); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// SetDefault handles PUT /addresses/:id/default.
func (h *Handler) SetDefault(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	addressID, ok := addressIDParam(c)
	if !ok {
		return
	}
	dto, err := h.svc.SetDefault(c.Request.Context(), userID, addressID)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, dto)
}

func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return uuid.Nil, false
	}
	return userID, true
}

// addressIDParam parses the :id path parameter. A malformed UUID is treated as
// an unknown address so GET/DELETE/PATCH/PUT all return the same 404 envelope.
func addressIDParam(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "address not found")
		return uuid.Nil, false
	}
	return id, true
}

// decodeJSON decodes exactly one JSON value from the request body, rejecting
// empty bodies, malformed JSON, unknown fields and trailing values.
func decodeJSON(c *gin.Context, dst any) error {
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

func writeDecodeError(c *gin.Context) {
	response.Error(c, http.StatusBadRequest, response.CodeValidationError, "invalid request body")
}

// writeError maps service errors to the API error envelope. Unexpected errors
// are logged by type only; raw errors, bodies and PII never reach logs.
func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		response.Error(c, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details...)
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(c.Request.Context(), "address: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", c.GetString(response.RequestIDContextKey),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
