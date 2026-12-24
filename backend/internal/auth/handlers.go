package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const refreshCookieName = "refresh_token"

// Handler exposes the authentication HTTP endpoints.
type Handler struct {
	svc    *Service
	cfg    *config.Config
	logger *slog.Logger
}

// NewHandler builds a Handler around an auth service.
func NewHandler(svc *Service) *Handler {
	h := &Handler{svc: svc, logger: slog.Default()}
	if svc != nil {
		h.cfg = svc.cfg
		if svc.logger != nil {
			h.logger = svc.logger
		}
	}
	return h
}

// Register handles POST /auth/register.
func (h *Handler) Register(c *gin.Context) {
	var body struct {
		FullName  string `json:"fullName"`
		Email     string `json:"email"`
		Password  string `json:"password"`
		Phone     string `json:"phone"`
		Gender    string `json:"gender"`
		AvatarKey string `json:"avatarKey"`
	}
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	result, err := h.svc.Register(c.Request.Context(), RegisterInput{
		FullName:  body.FullName,
		Email:     body.Email,
		Password:  body.Password,
		Phone:     body.Phone,
		Gender:    body.Gender,
		AvatarKey: body.AvatarKey,
	}, requestMeta(c))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, result)
}

// Login handles POST /auth/login.
func (h *Handler) Login(c *gin.Context) {
	var body struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		RememberMe *bool  `json:"rememberMe"`
	}
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	rememberMe := true
	if body.RememberMe != nil {
		rememberMe = *body.RememberMe
	}
	result, err := h.svc.Login(c.Request.Context(), body.Email, body.Password, rememberMe, requestMeta(c))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	h.writeAuthResult(c, result, isNativeClient(c))
}

// Refresh handles POST /auth/refresh.
func (h *Handler) Refresh(c *gin.Context) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeOptionalJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	raw := body.RefreshToken
	if raw == "" {
		raw = refreshCookie(c)
	}
	result, err := h.svc.Refresh(c.Request.Context(), raw, requestMeta(c))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	native := isNativeClient(c) || body.RefreshToken != ""
	h.writeAuthResult(c, result, native)
}

// Logout handles POST /auth/logout.
func (h *Handler) Logout(c *gin.Context) {
	clearRefreshCookie(c, h.cfg)

	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := decodeOptionalJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	userID, ok := CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return
	}
	raw := body.RefreshToken
	if raw == "" {
		raw = refreshCookie(c)
	}
	if err := h.svc.Logout(c.Request.Context(), userID, raw); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// Me handles GET /auth/me.
func (h *Handler) Me(c *gin.Context) {
	user, ok := CurrentUser(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return
	}
	response.OK(c, user)
}

// ForgotPassword handles POST /auth/forgot-password.
func (h *Handler) ForgotPassword(c *gin.Context) {
	var body struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	if err := h.svc.ForgotPassword(c.Request.Context(), body.Email); err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) {
			writeError(c, h.logger, err)
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "auth: forgot password failed",
			"error_type", fmt.Sprintf("%T", err),
			"request_id", c.GetString(response.RequestIDContextKey),
			"path", c.Request.URL.Path,
		)
	}
	response.Accepted(c, gin.H{"message": MessageForgotPassword})
}

// ResetPassword handles POST /auth/reset-password.
func (h *Handler) ResetPassword(c *gin.Context) {
	var body struct {
		Token       string `json:"token"`
		NewPassword string `json:"newPassword"`
	}
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), body.Token, body.NewPassword); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// VerifyEmail handles POST /auth/verify-email.
func (h *Handler) VerifyEmail(c *gin.Context) {
	var body struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	result, err := h.svc.VerifyEmail(c.Request.Context(), body.Email, body.Code, requestMeta(c))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	h.writeAuthResult(c, result, isNativeClient(c))
}

// ResendVerification handles POST /auth/resend-verification.
func (h *Handler) ResendVerification(c *gin.Context) {
	var body struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	if err := h.svc.ResendVerification(c.Request.Context(), body.Email); err != nil {
		var httpErr *HTTPError
		if errors.As(err, &httpErr) {
			writeError(c, h.logger, err)
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "auth: resend verification failed",
			"error_type", fmt.Sprintf("%T", err),
			"request_id", c.GetString(response.RequestIDContextKey),
			"path", c.Request.URL.Path,
		)
	}
	response.Accepted(c, gin.H{"message": MessageResendVerification})
}

// ChangePassword handles POST /auth/change-password.
func (h *Handler) ChangePassword(c *gin.Context) {
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := decodeJSON(c, &body); err != nil {
		writeDecodeError(c)
		return
	}
	userID, ok := CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return
	}
	raw := refreshCookie(c)
	if err := h.svc.ChangePassword(c.Request.Context(), userID, body.CurrentPassword, body.NewPassword, raw); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// ListSessions handles GET /auth/sessions.
func (h *Handler) ListSessions(c *gin.Context) {
	userID, ok := CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return
	}
	sessions, err := h.svc.ListSessions(c.Request.Context(), userID, refreshCookie(c))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	if sessions == nil {
		sessions = []SessionDTO{}
	}
	c.JSON(http.StatusOK, gin.H{
		"data": sessions,
		"meta": gin.H{"count": len(sessions)},
	})
}

// RevokeSession handles DELETE /auth/sessions/:sessionId.
func (h *Handler) RevokeSession(c *gin.Context) {
	userID, ok := CurrentUserID(c)
	if !ok {
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
		return
	}
	sessionID, err := uuid.Parse(c.Param("sessionId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, response.CodeValidationError, "invalid session id",
			response.Detail{Field: "sessionId", Issue: "must be a valid UUID"})
		return
	}
	if err := h.svc.RevokeSession(c.Request.Context(), userID, sessionID); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// authSessionResponse is the session payload returned by login, refresh and
// email verification.
type authSessionResponse struct {
	User         UserDTO `json:"user"`
	AccessToken  string  `json:"accessToken"`
	RefreshToken string  `json:"refreshToken,omitempty"`
	TokenType    string  `json:"tokenType"`
	ExpiresIn    int     `json:"expiresIn"`
}

// writeAuthResult writes the session envelope. Native clients receive the
// refresh token in the JSON body; browser clients receive it as an HttpOnly
// cookie instead.
func (h *Handler) writeAuthResult(c *gin.Context, result AuthResult, native bool) {
	payload := authSessionResponse{
		User:        result.User,
		AccessToken: result.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   result.ExpiresIn,
	}
	if native {
		payload.RefreshToken = result.RefreshToken
	} else {
		setRefreshCookie(c, h.cfg, result.RefreshToken, result.RefreshExpiresAt)
	}
	response.OK(c, payload)
}

func requestMeta(c *gin.Context) RequestMeta {
	return RequestMeta{
		UserAgent: c.Request.UserAgent(),
		IP:        c.ClientIP(),
	}
}

func isNativeClient(c *gin.Context) bool {
	return strings.EqualFold(strings.TrimSpace(c.GetHeader("X-Client-Type")), "native")
}

func refreshCookie(c *gin.Context) string {
	value, err := c.Cookie(refreshCookieName)
	if err != nil {
		return ""
	}
	return value
}

func setRefreshCookie(c *gin.Context, cfg *config.Config, value string, expiresAt time.Time) {
	cookie := refreshCookieBase(cfg)
	cookie.Value = value
	cookie.Expires = expiresAt.UTC()
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge <= 0 {
		maxAge = 1
	}
	cookie.MaxAge = maxAge
	http.SetCookie(c.Writer, cookie)
}

// ClearRefreshCookie expires the refresh token cookie in the client browser.
func ClearRefreshCookie(c *gin.Context, cfg *config.Config) {
	clearRefreshCookie(c, cfg)
}

func clearRefreshCookie(c *gin.Context, cfg *config.Config) {
	cookie := refreshCookieBase(cfg)
	cookie.Value = ""
	cookie.MaxAge = -1
	cookie.Expires = time.Unix(1, 0).UTC()
	http.SetCookie(c.Writer, cookie)
}

func refreshCookieBase(cfg *config.Config) *http.Cookie {
	cookie := &http.Cookie{
		Name:     refreshCookieName,
		Path:     "/api/v1/auth",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	if cfg == nil {
		return cookie
	}
	cookie.Secure = cfg.CookieSecure
	cookie.Domain = cfg.CookieDomain
	switch strings.ToLower(strings.TrimSpace(cfg.CookieSameSite)) {
	case "none":
		cookie.SameSite = http.SameSiteNoneMode
	case "strict":
		cookie.SameSite = http.SameSiteStrictMode
	default:
		cookie.SameSite = http.SameSiteLaxMode
	}
	return cookie
}

// decodeJSON decodes exactly one JSON value from the request body. Empty
// bodies, malformed JSON and trailing values are rejected.
func decodeJSON(c *gin.Context, dst any) error {
	return decodeBody(c, dst, false)
}

// decodeOptionalJSON decodes one JSON value, treating an empty body as a
// no-op.
func decodeOptionalJSON(c *gin.Context, dst any) error {
	return decodeBody(c, dst, true)
}

func decodeBody(c *gin.Context, dst any, optional bool) error {
	if c.Request.Body == nil {
		if optional {
			return nil
		}
		return errors.New("empty request body")
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if optional && errors.Is(err, io.EOF) {
			return nil
		}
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
// are logged by type only; raw errors, bodies, tokens and PII never reach logs.
func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		if httpErr.RetryAfter > 0 {
			seconds := int(math.Ceil(httpErr.RetryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			c.Header("Retry-After", strconv.Itoa(seconds))
		}
		response.Error(c, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details...)
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(c.Request.Context(), "auth: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", c.GetString(response.RequestIDContextKey),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
