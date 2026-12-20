package auth

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// currentUserContextKey is the gin context key holding the authenticated
// UserDTO. It is unexported so only this package can populate it.
const currentUserContextKey = "auth.current_user"

// RequireAuth authenticates a request from its Bearer access token, loads the
// current user row from the database and stores the resulting UserDTO in the
// gin context. Tokens are never logged.
func (s *Service) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
			return
		}
		if s == nil || s.signer == nil {
			response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token")
			return
		}
		claims, err := s.signer.Parse(token, time.Now().UTC())
		if err != nil {
			response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token")
			return
		}
		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token")
			return
		}
		if s.q == nil {
			response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token")
			return
		}

		user, err := s.q.GetUserByID(c.Request.Context(), userID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token")
				return
			}
			logger := s.logger
			if logger == nil {
				logger = slog.Default()
			}
			logger.ErrorContext(c.Request.Context(), "auth: load current user failed",
				"error_type", fmt.Sprintf("%T", err),
				"request_id", c.GetString(response.RequestIDContextKey),
				"path", c.Request.URL.Path,
			)
			response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
			return
		}
		if user.IsBlocked {
			response.Error(c, http.StatusForbidden, response.CodeForbidden, "account is blocked")
			return
		}

		c.Set(currentUserContextKey, UserDTOFromRow(user))
		c.Next()
	}
}

// RequireRole enforces that the authenticated user has the given role. It must
// run after RequireAuth.
func (s *Service) RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := CurrentUser(c)
		if !ok {
			response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header")
			return
		}
		if user.Role != role {
			response.Error(c, http.StatusForbidden, response.CodeForbidden, "insufficient permissions")
			return
		}
		c.Next()
	}
}

// CurrentUser returns the authenticated user stored by RequireAuth.
func CurrentUser(c *gin.Context) (UserDTO, bool) {
	v, ok := c.Get(currentUserContextKey)
	if !ok {
		return UserDTO{}, false
	}
	user, ok := v.(UserDTO)
	if !ok {
		return UserDTO{}, false
	}
	return user, true
}

// CurrentUserID returns the authenticated user's UUID stored by RequireAuth.
func CurrentUserID(c *gin.Context) (uuid.UUID, bool) {
	user, ok := CurrentUser(c)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(user.ID)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

// bearerToken extracts a single token from an "Authorization: Bearer <token>"
// header. The scheme is matched case-insensitively.
func bearerToken(header string) (string, bool) {
	fields := strings.Fields(header)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}
	if fields[1] == "" {
		return "", false
	}
	return fields[1], true
}
