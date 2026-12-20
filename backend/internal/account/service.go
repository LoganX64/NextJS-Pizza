// Package account implements customer profile, preference and account
// deletion business logic and its HTTP handlers.
package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const languageIssue = "must be one of english, hindi, or marathi"

// UpdateProfileInput is the payload for a partial profile update. Raw message
// fields distinguish an absent property (len == 0) from an explicit null.
type UpdateProfileInput struct {
	FullName  json.RawMessage `json:"fullName"`
	Phone     json.RawMessage `json:"phone"`
	Gender    json.RawMessage `json:"gender"`
	AvatarKey json.RawMessage `json:"avatarKey"`
}

// PreferencesInput is the payload for a partial preference update. Raw message
// fields distinguish an absent property (len == 0) from an explicit null.
type PreferencesInput struct {
	NotificationsEnabled json.RawMessage `json:"notificationsEnabled"`
	Language             json.RawMessage `json:"language"`
}

// DeleteAccountInput is the payload for account deletion.
type DeleteAccountInput struct {
	Password json.RawMessage `json:"password"`
}

// Service implements customer account business logic.
type Service struct {
	cfg    *config.Config
	logger *slog.Logger
	pool   *pgxpool.Pool
	q      *sqlc.Queries
}

// NewService wires the account service. A nil logger falls back to
// slog.Default. The config and database pool are required.
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool) (*Service, error) {
	if cfg == nil {
		return nil, errors.New("account: config is required")
	}
	if pool == nil {
		return nil, errors.New("account: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		cfg:    cfg,
		logger: logger,
		pool:   pool,
		q:      sqlc.New(pool),
	}, nil
}

// GetProfile loads the current user row and returns its public DTO.
func (s *Service) GetProfile(ctx context.Context, userID uuid.UUID) (auth.UserDTO, error) {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.UserDTO{}, unauthenticatedError()
		}
		return auth.UserDTO{}, err
	}
	return auth.UserDTOFromRow(user), nil
}

// UpdateProfile validates and applies a partial update of fullName, phone,
// gender and avatarKey. Unchanged fields keep their stored values; in
// particular, changing gender never overwrites the stored avatar key.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, in UpdateProfileInput) (auth.UserDTO, error) {
	hasFullName := rawPresent(in.FullName)
	hasPhone := rawPresent(in.Phone)
	hasGender := rawPresent(in.Gender)
	hasAvatarKey := rawPresent(in.AvatarKey)
	if !hasFullName && !hasPhone && !hasGender && !hasAvatarKey {
		return auth.UserDTO{}, atLeastOneFieldError()
	}

	var details []response.Detail

	var fullName string
	if hasFullName {
		raw, ok := decodeStringField(in.FullName)
		if !ok {
			details = append(details, response.Detail{Field: "fullName", Issue: "must be a string"})
		} else if cleaned, err := auth.CleanFullName(raw); err != nil {
			details = append(details, response.Detail{Field: "fullName", Issue: err.Error()})
		} else {
			fullName = cleaned
		}
	}

	var phone pgtype.Text
	if hasPhone {
		raw, ok := decodeStringField(in.Phone)
		switch {
		case rawIsNull(in.Phone):
			phone = pgtype.Text{}
		case !ok:
			details = append(details, response.Detail{Field: "phone", Issue: "must be a string or null"})
		case strings.TrimSpace(raw) == "":
			phone = pgtype.Text{}
		default:
			normalized, err := auth.NormalizePhone(raw)
			if err != nil {
				details = append(details, response.Detail{Field: "phone", Issue: err.Error()})
			} else {
				phone = pgtype.Text{String: normalized, Valid: true}
			}
		}
	}

	var gender pgtype.Text
	if hasGender {
		raw, ok := decodeStringField(in.Gender)
		switch {
		case rawIsNull(in.Gender):
			gender = pgtype.Text{}
		case !ok:
			details = append(details, response.Detail{Field: "gender", Issue: "must be a string or null"})
		case !auth.ValidateGender(strings.TrimSpace(raw)):
			details = append(details, response.Detail{Field: "gender", Issue: "must be one of male, female, or other"})
		default:
			gender = pgtype.Text{String: strings.TrimSpace(raw), Valid: true}
		}
	}

	var avatarKey string
	if hasAvatarKey {
		raw, ok := decodeStringField(in.AvatarKey)
		trimmed := strings.TrimSpace(raw)
		switch {
		case !ok:
			details = append(details, response.Detail{Field: "avatarKey", Issue: "must be a string"})
		case !auth.AvatarKeyAllowed(trimmed, s.cfg.AvatarKeys):
			details = append(details, response.Detail{Field: "avatarKey", Issue: "is not an allowed avatar key"})
		default:
			avatarKey = trimmed
		}
	}

	if len(details) > 0 {
		return auth.UserDTO{}, validationError(details...)
	}

	current, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.UserDTO{}, unauthenticatedError()
		}
		return auth.UserDTO{}, err
	}

	params := sqlc.UpdateUserProfileParams{
		ID:        userID,
		FullName:  current.FullName,
		Phone:     current.Phone,
		Gender:    current.Gender,
		AvatarKey: current.AvatarKey,
	}
	if hasFullName {
		params.FullName = fullName
	}
	if hasPhone {
		params.Phone = phone
	}
	if hasGender {
		params.Gender = gender
	}
	if hasAvatarKey {
		params.AvatarKey = avatarKey
	}

	updated, err := s.q.UpdateUserProfile(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.UserDTO{}, unauthenticatedError()
		}
		return auth.UserDTO{}, err
	}
	return auth.UserDTOFromRow(updated), nil
}

// UpdatePreferences validates and applies a partial update to the user's
// language and optional-email notification preference.
func (s *Service) UpdatePreferences(ctx context.Context, userID uuid.UUID, in PreferencesInput) (auth.UserDTO, error) {
	hasNotifications := rawPresent(in.NotificationsEnabled)
	hasLanguage := rawPresent(in.Language)
	if !hasNotifications && !hasLanguage {
		return auth.UserDTO{}, atLeastOneFieldError()
	}

	var details []response.Detail

	var notificationsEnabled bool
	if hasNotifications {
		value, ok := decodeBoolField(in.NotificationsEnabled)
		if !ok {
			details = append(details, response.Detail{Field: "notificationsEnabled", Issue: "must be a boolean"})
		} else {
			notificationsEnabled = value
		}
	}

	var language string
	if hasLanguage {
		raw, ok := decodeStringField(in.Language)
		if !ok {
			details = append(details, response.Detail{Field: "language", Issue: languageIssue})
		} else {
			trimmed := strings.TrimSpace(raw)
			switch trimmed {
			case "english", "hindi", "marathi":
				language = trimmed
			default:
				details = append(details, response.Detail{Field: "language", Issue: languageIssue})
			}
		}
	}

	if len(details) > 0 {
		return auth.UserDTO{}, validationError(details...)
	}

	current, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.UserDTO{}, unauthenticatedError()
		}
		return auth.UserDTO{}, err
	}

	params := sqlc.UpdateUserPreferencesParams{
		ID:                   userID,
		NotificationsEnabled: current.NotificationsEnabled,
		Language:             current.Language,
	}
	if hasNotifications {
		params.NotificationsEnabled = notificationsEnabled
	}
	if hasLanguage {
		params.Language = language
	}

	updated, err := s.q.UpdateUserPreferences(ctx, params)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.UserDTO{}, unauthenticatedError()
		}
		return auth.UserDTO{}, err
	}
	return auth.UserDTOFromRow(updated), nil
}

// DeleteAccount verifies the user's password, revokes every refresh token and
// soft-deletes the account in a single transaction. The email is anonymized so
// the original address becomes reusable immediately and orders are retained.
func (s *Service) DeleteAccount(ctx context.Context, userID uuid.UUID, in DeleteAccountInput) error {
	if !rawPresent(in.Password) || rawIsNull(in.Password) {
		return fieldValidationError("password", "is required")
	}
	password, ok := decodeStringField(in.Password)
	if !ok {
		return fieldValidationError("password", "must be a string")
	}
	if password == "" {
		return fieldValidationError("password", "is required")
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return unauthenticatedError()
		}
		return err
	}

	matches, err := auth.VerifyPassword(password, user.PasswordHash)
	if err != nil || !matches {
		return incorrectPasswordError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := qtx.RevokeAllUserRefreshTokens(ctx, userID); err != nil {
		return err
	}
	deleted, err := qtx.SoftDeleteUser(ctx, sqlc.SoftDeleteUserParams{
		ID:    userID,
		Email: fmt.Sprintf("deleted+%s@invalid.local", newUUID()),
	})
	if err != nil {
		return err
	}
	if deleted != 1 {
		return unauthenticatedError()
	}
	return tx.Commit(ctx)
}

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func rawPresent(raw json.RawMessage) bool {
	return len(raw) > 0
}

func rawIsNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// decodeStringField parses a present, non-null JSON string. It reports ok=false
// for null and non-string values.
func decodeStringField(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", false
	}
	var value string
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return "", false
	}
	return value, true
}

// decodeBoolField parses a present JSON boolean. It reports ok=false for null
// and non-boolean values.
func decodeBoolField(raw json.RawMessage) (bool, bool) {
	switch string(bytes.TrimSpace(raw)) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}
