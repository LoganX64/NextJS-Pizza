package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/ratelimit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Public generic messages used to avoid account enumeration.
const (
	MessageForgotPassword     = "If an account exists, a reset link was sent."
	MessageResendVerification = "If an account exists and is not verified, a verification code was sent."
)

const (
	otpPurposeEmailVerification = "email_verification"
	actionPurposePasswordReset  = "password_reset"

	maxUserAgentLength = 512
)

var otpCodePattern = regexp.MustCompile(`^[0-9]{6}$`)

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

// RequestMeta carries client metadata recorded with issued sessions.
type RequestMeta struct {
	UserAgent string
	IP        string
}

// RegisterInput is the payload for customer registration.
type RegisterInput struct {
	FullName  string
	Email     string
	Password  string
	Phone     string
	Gender    string
	AvatarKey string
}

// UserDTO is the public representation of a user.
type UserDTO struct {
	ID                   string  `json:"id"`
	FullName             string  `json:"fullName"`
	Email                string  `json:"email"`
	Phone                *string `json:"phone"`
	Gender               *string `json:"gender"`
	AvatarKey            string  `json:"avatarKey"`
	Role                 string  `json:"role"`
	EmailVerified        bool    `json:"emailVerified"`
	Language             string  `json:"language"`
	NotificationsEnabled bool    `json:"notificationsEnabled"`
	CreatedAt            string  `json:"createdAt"`
}

// RegisterResult is returned by Register.
type RegisterResult struct {
	User                     UserDTO `json:"user"`
	VerificationRequired     bool    `json:"verificationRequired"`
	ResendAvailableInSeconds int     `json:"resendAvailableInSeconds"`
}

// AuthResult is the result of a successful authentication or token refresh.
type AuthResult struct {
	User             UserDTO
	AccessToken      string
	RefreshToken     string
	ExpiresIn        int
	RememberMe       bool
	RefreshExpiresAt time.Time
}

// SessionDTO describes one active refresh-token family for a user.
type SessionDTO struct {
	ID         string  `json:"id"`
	UserAgent  *string `json:"userAgent"`
	IP         *string `json:"ip"`
	Current    bool    `json:"current"`
	CreatedAt  string  `json:"createdAt"`
	LastUsedAt *string `json:"lastUsedAt"`
}

// CleanupResult reports how many stale rows were removed by housekeeping.
type CleanupResult struct {
	StaleOTPs         int64
	ExcessOTPs        int64
	StaleActionTokens int64
}

// Service implements the identity business logic.
type Service struct {
	cfg      *config.Config
	logger   *slog.Logger
	pool     *pgxpool.Pool
	q        *sqlc.Queries
	signer   *TokenSigner
	notifier notify.Notifier
	limiter  *ratelimit.Limiter
}

// NewService wires the auth service. A nil logger and notifier fall back to
// slog.Default and the log notifier. The query layer is only created when a
// pool is supplied.
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool, limiter *ratelimit.Limiter, notifier notify.Notifier) (*Service, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if notifier == nil {
		notifier = notify.NewLogNotifier(logger)
	}
	signer, err := NewTokenSigner(cfg.JWTSecret, cfg.JWTAccessTTL)
	if err != nil {
		return nil, err
	}
	s := &Service{
		cfg:      cfg,
		logger:   logger,
		pool:     pool,
		signer:   signer,
		notifier: notifier,
		limiter:  limiter,
	}
	if pool != nil {
		s.q = sqlc.New(pool)
	}
	return s, nil
}

// UserDTOFromRow maps a database user row to its public DTO.
func UserDTOFromRow(u sqlc.User) UserDTO {
	return UserDTO{
		ID:                   u.ID.String(),
		FullName:             u.FullName,
		Email:                u.Email,
		Phone:                textPointer(u.Phone),
		Gender:               textPointer(u.Gender),
		AvatarKey:            u.AvatarKey,
		Role:                 u.Role,
		EmailVerified:        u.EmailVerifiedAt.Valid,
		Language:             u.Language,
		NotificationsEnabled: u.NotificationsEnabled,
		CreatedAt:            formatTime(u.CreatedAt.Time),
	}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func stringPointer(s string) *string {
	return &s
}

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func parseRequestMeta(meta RequestMeta) (pgtype.Text, *netip.Addr) {
	var userAgent pgtype.Text
	if ua := truncateRunes(strings.TrimSpace(meta.UserAgent), maxUserAgentLength); ua != "" {
		userAgent = pgtype.Text{String: ua, Valid: true}
	}
	var ip *netip.Addr
	if raw := strings.TrimSpace(meta.IP); raw != "" {
		if addr, err := netip.ParseAddr(raw); err == nil {
			ip = &addr
		}
	}
	return userAgent, ip
}

// --- Error helpers -----------------------------------------------------------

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

func invalidCodeError() *HTTPError {
	return &HTTPError{Status: 400, Code: response.CodeInvalidCode, Message: "invalid or expired verification code"}
}

func invalidResetTokenError() *HTTPError {
	return &HTTPError{
		Status:  400,
		Code:    response.CodeValidationError,
		Message: "invalid or expired reset token",
		Details: []response.Detail{{Field: "token", Issue: "invalid or expired"}},
	}
}

func invalidCredentialsError() *HTTPError {
	return &HTTPError{Status: 401, Code: response.CodeUnauthenticated, Message: "invalid email or password"}
}

func unauthenticatedError(message string) *HTTPError {
	return &HTTPError{Status: 401, Code: response.CodeUnauthenticated, Message: message}
}

func forbiddenBlockedError() *HTTPError {
	return &HTTPError{Status: 403, Code: response.CodeForbidden, Message: "account is blocked"}
}

func conflictEmailError() *HTTPError {
	return &HTTPError{Status: 409, Code: response.CodeConflict, Message: "email already registered"}
}

func tokenReusedError() *HTTPError {
	return &HTTPError{Status: 401, Code: response.CodeTokenReused, Message: "refresh token reuse detected"}
}

func sessionNotFoundError() *HTTPError {
	return &HTTPError{Status: 404, Code: response.CodeNotFound, Message: "session not found"}
}

func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	if err != nil {
		s.logger.ErrorContext(ctx, "auth operation failed", "scope", scope, "error_type", fmt.Sprintf("%T", err))
	} else {
		s.logger.ErrorContext(ctx, "auth operation failed", "scope", scope)
	}
	return &HTTPError{Status: 500, Code: response.CodeInternalError, Message: "internal server error"}
}

// --- Rate limiting helpers ---------------------------------------------------

// allow calls the limiter and fails open when Redis errors. Only the scope and
// error type are logged; keys and values never are.
func (s *Service) allow(ctx context.Context, scope, key string, limit int, window time.Duration) ratelimit.Decision {
	if s.limiter == nil {
		return ratelimit.Decision{Allowed: true}
	}
	decision := s.limiter.Allow(ctx, key, limit, window)
	if decision.Err != nil {
		s.logger.WarnContext(ctx, "rate limiter unavailable; allowing request",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", decision.Err),
		)
		return ratelimit.Decision{Allowed: true}
	}
	return decision
}

func rateLimitError(decision ratelimit.Decision) *HTTPError {
	retryAfter := decision.RetryAfter
	if retryAfter < time.Second {
		retryAfter = time.Second
	}
	return &HTTPError{
		Status:     429,
		Code:       response.CodeRateLimited,
		Message:    "too many requests, please try again later",
		RetryAfter: retryAfter,
	}
}

// --- Notifier / OTP helpers --------------------------------------------------

func (s *Service) sendVerificationOTP(ctx context.Context, user sqlc.User, code string) {
	if s.notifier == nil {
		return
	}
	if err := s.notifier.SendVerificationOTP(ctx, user.Email, user.FullName, code, s.cfg.OTPTTL); err != nil {
		s.logger.WarnContext(ctx, "verification email delivery failed",
			"kind", otpPurposeEmailVerification,
			"error_type", fmt.Sprintf("%T", err),
		)
	}
}

// createVerificationOTP stores a fresh email-verification OTP in its own
// transaction, invalidating any older unconsumed OTPs for the same purpose.
func (s *Service) createVerificationOTP(ctx context.Context, userID uuid.UUID, now time.Time) (string, error) {
	code, err := GenerateOTP()
	if err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)
	if err := qtx.InvalidateEmailOTPCodes(ctx, sqlc.InvalidateEmailOTPCodesParams{
		UserID:  userID,
		Purpose: otpPurposeEmailVerification,
	}); err != nil {
		return "", err
	}
	if _, err := qtx.CreateEmailOTPCode(ctx, sqlc.CreateEmailOTPCodeParams{
		ID:        newUUID(),
		UserID:    userID,
		Purpose:   otpPurposeEmailVerification,
		CodeHash:  HashOTP(code),
		ExpiresAt: timestamp(now.Add(s.cfg.OTPTTL)),
	}); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return code, nil
}

// trySendLoginVerification attempts to send a fresh OTP during login for an
// unverified account. Denials and failures are swallowed: login must still
// return EMAIL_NOT_VERIFIED.
func (s *Service) trySendLoginVerification(ctx context.Context, user sqlc.User, now time.Time) {
	emailHash := HashToken(user.Email)
	cooldownKey := "auth:otp:cooldown:" + emailHash
	if d := s.allow(ctx, "auth_login_otp_cooldown", cooldownKey, 1, s.cfg.OTPResendCooldown); !d.Allowed {
		return
	}
	hourKey := "auth:otp:hour:" + emailHash
	if d := s.allow(ctx, "auth_login_otp_hour", hourKey, s.cfg.OTPMaxResendsPerWindow, s.cfg.OTPResendWindow); !d.Allowed {
		return
	}
	code, err := s.createVerificationOTP(ctx, user.ID, now)
	if err != nil {
		s.logger.WarnContext(ctx, "failed to create login verification code",
			"kind", otpPurposeEmailVerification,
			"error_type", fmt.Sprintf("%T", err),
		)
		return
	}
	s.sendVerificationOTP(ctx, user, code)
}

// dummyPasswordHash lazily computes a valid Argon2id hash used to equalize
// timing when login is attempted for an unknown email address.
func dummyPasswordHash() string {
	dummyHashOnce.Do(func() {
		h, err := HashPassword("invalid-password-123")
		if err == nil {
			dummyHash = h
		}
	})
	return dummyHash
}

// issueSession creates a refresh token row and signs an access token within
// the caller's query/transaction context.
type issuedSession struct {
	accessToken  string
	refreshToken string
	expiresAt    time.Time
}

func (s *Service) issueSession(ctx context.Context, q *sqlc.Queries, user sqlc.User, ttl time.Duration, meta RequestMeta, now time.Time) (issuedSession, error) {
	rawToken, err := GenerateToken()
	if err != nil {
		return issuedSession{}, err
	}
	expiresAt := now.Add(ttl).UTC()
	userAgent, ip := parseRequestMeta(meta)
	if _, err := q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		ID:                newUUID(),
		UserID:            user.ID,
		TokenHash:         HashToken(rawToken),
		FamilyID:          newUUID(),
		ExpiresAt:         timestamp(expiresAt),
		RevokedAt:         pgtype.Timestamptz{},
		ReplacedByTokenID: uuid.NullUUID{},
		UserAgent:         userAgent,
		Ip:                ip,
		LastUsedAt:        pgtype.Timestamptz{},
	}); err != nil {
		return issuedSession{}, err
	}
	if err := q.SetUserLastLogin(ctx, user.ID); err != nil {
		return issuedSession{}, err
	}
	accessToken, err := s.signer.Sign(user.ID, user.Role, now)
	if err != nil {
		return issuedSession{}, err
	}
	return issuedSession{
		accessToken:  accessToken,
		refreshToken: rawToken,
		expiresAt:    expiresAt,
	}, nil
}

func (s *Service) expiresInSeconds() int {
	return int(s.cfg.JWTAccessTTL.Seconds())
}

// --- Register ----------------------------------------------------------------

// Register validates input, creates an unverified customer, stores a fresh OTP
// and sends it by email. No session is issued.
func (s *Service) Register(ctx context.Context, in RegisterInput, meta RequestMeta) (RegisterResult, error) {
	var details []response.Detail

	fullName, err := CleanFullName(in.FullName)
	if err != nil {
		details = append(details, response.Detail{Field: "fullName", Issue: err.Error()})
	}
	email := NormalizeEmail(in.Email)
	if err := ValidateEmail(email); err != nil {
		details = append(details, response.Detail{Field: "email", Issue: err.Error()})
	}
	if err := ValidatePassword(in.Password); err != nil {
		details = append(details, response.Detail{Field: "password", Issue: err.Error()})
	}
	var phone string
	if strings.TrimSpace(in.Phone) != "" {
		phone, err = NormalizePhone(in.Phone)
		if err != nil {
			details = append(details, response.Detail{Field: "phone", Issue: err.Error()})
		}
	}
	gender := strings.TrimSpace(in.Gender)
	if gender != "" && !ValidateGender(gender) {
		details = append(details, response.Detail{Field: "gender", Issue: "must be one of male, female, or other"})
	}
	avatarKey := strings.TrimSpace(in.AvatarKey)
	if avatarKey != "" && !AvatarKeyAllowed(avatarKey, s.cfg.AvatarKeys) {
		details = append(details, response.Detail{Field: "avatarKey", Issue: "is not an allowed avatar key"})
	}
	if len(details) > 0 {
		return RegisterResult{}, validationError(details...)
	}
	if avatarKey == "" {
		avatarKey = DefaultAvatarKey(gender)
	}

	if decision := s.allow(ctx, "auth_register_ip", "auth:register:ip:"+meta.IP, s.cfg.RateLimitRegisterIPPerHour, time.Hour); !decision.Allowed {
		return RegisterResult{}, rateLimitError(decision)
	}

	passwordHash, err := HashPassword(in.Password)
	if err != nil {
		return RegisterResult{}, s.internalError(ctx, "register_hash_password", err)
	}

	user, err := s.q.CreateUser(ctx, sqlc.CreateUserParams{
		ID:                   newUUID(),
		Email:                email,
		PasswordHash:         passwordHash,
		FullName:             fullName,
		Phone:                pgtype.Text{String: phone, Valid: phone != ""},
		PhoneVerifiedAt:      pgtype.Timestamptz{},
		Gender:               pgtype.Text{String: gender, Valid: gender != ""},
		AvatarKey:            avatarKey,
		Role:                 "customer",
		EmailVerifiedAt:      pgtype.Timestamptz{},
		IsBlocked:            false,
		Language:             "english",
		NotificationsEnabled: true,
		LastLoginAt:          pgtype.Timestamptz{},
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return RegisterResult{}, conflictEmailError()
		}
		return RegisterResult{}, s.internalError(ctx, "register_create_user", err)
	}

	now := time.Now().UTC()
	code, err := s.createVerificationOTP(ctx, user.ID, now)
	if err != nil {
		return RegisterResult{}, s.internalError(ctx, "register_create_otp", err)
	}

	s.sendVerificationOTP(ctx, user, code)

	// Start the resend cooldown so an immediate resend is rate limited. The
	// hourly resend counter is intentionally not incremented here.
	emailHash := HashToken(email)
	s.allow(ctx, "auth_register_otp_cooldown", "auth:otp:cooldown:"+emailHash, 1, s.cfg.OTPResendCooldown)

	return RegisterResult{
		User:                     UserDTOFromRow(user),
		VerificationRequired:     true,
		ResendAvailableInSeconds: int(s.cfg.OTPResendCooldown.Seconds()),
	}, nil
}

// --- VerifyEmail -------------------------------------------------------------

// VerifyEmail validates a 6-digit OTP, marks the email as verified and starts
// a session.
func (s *Service) VerifyEmail(ctx context.Context, email, code string, meta RequestMeta) (AuthResult, error) {
	normalized := NormalizeEmail(email)
	if err := ValidateEmail(normalized); err != nil {
		return AuthResult{}, fieldValidationError("email", err.Error())
	}
	if !otpCodePattern.MatchString(code) {
		return AuthResult{}, fieldValidationError("code", "must be a 6-digit code")
	}

	if decision := s.allow(ctx, "auth_verify_ip", "auth:verify:ip:"+meta.IP, s.cfg.RateLimitVerifyIPRPM, time.Minute); !decision.Allowed {
		return AuthResult{}, rateLimitError(decision)
	}

	now := time.Now().UTC()
	user, err := s.q.GetUserByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, invalidCodeError()
		}
		return AuthResult{}, s.internalError(ctx, "verify_email_lookup", err)
	}
	if user.IsBlocked {
		return AuthResult{}, forbiddenBlockedError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "verify_email_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	otp, err := qtx.GetLatestEmailOTPCodeForUpdate(ctx, sqlc.GetLatestEmailOTPCodeForUpdateParams{
		UserID:  user.ID,
		Purpose: otpPurposeEmailVerification,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, invalidCodeError()
		}
		return AuthResult{}, s.internalError(ctx, "verify_email_otp_lookup", err)
	}

	if int(otp.Attempts) >= s.cfg.OTPMaxAttempts || !otp.ExpiresAt.Valid || !otp.ExpiresAt.Time.After(now) {
		if _, consumeErr := qtx.ConsumeEmailOTPCode(ctx, otp.ID); consumeErr != nil {
			s.logger.WarnContext(ctx, "failed to consume exhausted verification code",
				"scope", "verify_email",
				"error_type", fmt.Sprintf("%T", consumeErr),
			)
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			s.logger.WarnContext(ctx, "failed to commit exhausted verification code state",
				"scope", "verify_email",
				"error_type", fmt.Sprintf("%T", commitErr),
			)
		}
		return AuthResult{}, invalidCodeError()
	}

	if !ConstantTimeEqual(HashOTP(code), otp.CodeHash) {
		updated, incErr := qtx.IncrementEmailOTPCodeAttempts(ctx, otp.ID)
		if incErr != nil {
			return AuthResult{}, s.internalError(ctx, "verify_email_attempts", incErr)
		}
		if int(updated.Attempts) >= s.cfg.OTPMaxAttempts {
			if _, consumeErr := qtx.ConsumeEmailOTPCode(ctx, updated.ID); consumeErr != nil {
				s.logger.WarnContext(ctx, "failed to consume verification code after max attempts",
					"scope", "verify_email",
					"error_type", fmt.Sprintf("%T", consumeErr),
				)
			}
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			return AuthResult{}, s.internalError(ctx, "verify_email_attempts_commit", commitErr)
		}
		return AuthResult{}, invalidCodeError()
	}

	consumed, err := qtx.ConsumeEmailOTPCode(ctx, otp.ID)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "verify_email_consume", err)
	}
	if consumed != 1 {
		return AuthResult{}, invalidCodeError()
	}
	if err := qtx.InvalidateEmailOTPCodes(ctx, sqlc.InvalidateEmailOTPCodesParams{
		UserID:  user.ID,
		Purpose: otpPurposeEmailVerification,
	}); err != nil {
		return AuthResult{}, s.internalError(ctx, "verify_email_invalidate", err)
	}
	verifiedUser, err := qtx.SetUserEmailVerified(ctx, user.ID)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "verify_email_set_verified", err)
	}
	session, err := s.issueSession(ctx, qtx, verifiedUser, s.cfg.RefreshTokenTTLRemember, meta, now)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "verify_email_issue_session", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, s.internalError(ctx, "verify_email_commit", err)
	}

	return AuthResult{
		User:             UserDTOFromRow(verifiedUser),
		AccessToken:      session.accessToken,
		RefreshToken:     session.refreshToken,
		ExpiresIn:        s.expiresInSeconds(),
		RememberMe:       true,
		RefreshExpiresAt: session.expiresAt,
	}, nil
}

// --- ResendVerification ------------------------------------------------------

// ResendVerification sends a fresh OTP to an unverified, non-blocked account.
// It returns nil for unknown or already-verified emails and enforces the
// resend cooldown/hourly limits before touching the database.
func (s *Service) ResendVerification(ctx context.Context, email string) error {
	normalized := NormalizeEmail(email)
	if err := ValidateEmail(normalized); err != nil {
		return fieldValidationError("email", err.Error())
	}

	emailHash := HashToken(normalized)
	if decision := s.allow(ctx, "auth_resend_cooldown", "auth:otp:cooldown:"+emailHash, 1, s.cfg.OTPResendCooldown); !decision.Allowed {
		return rateLimitError(decision)
	}
	if decision := s.allow(ctx, "auth_resend_hour", "auth:otp:hour:"+emailHash, s.cfg.OTPMaxResendsPerWindow, s.cfg.OTPResendWindow); !decision.Allowed {
		return rateLimitError(decision)
	}

	user, err := s.q.GetUserByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "resend_verification_lookup", err)
	}
	if user.IsBlocked || user.EmailVerifiedAt.Valid {
		return nil
	}

	now := time.Now().UTC()
	code, err := s.createVerificationOTP(ctx, user.ID, now)
	if err != nil {
		return s.internalError(ctx, "resend_verification_create_otp", err)
	}
	s.sendVerificationOTP(ctx, user, code)
	return nil
}

// --- Login -------------------------------------------------------------------

// Login verifies credentials and starts a session for a verified, non-blocked
// account. Unverified accounts receive a fresh OTP when resend limits allow and
// always get EMAIL_NOT_VERIFIED.
func (s *Service) Login(ctx context.Context, email, password string, rememberMe bool, meta RequestMeta) (AuthResult, error) {
	normalized := NormalizeEmail(email)
	if err := ValidateEmail(normalized); err != nil {
		return AuthResult{}, fieldValidationError("email", err.Error())
	}
	if password == "" {
		return AuthResult{}, fieldValidationError("password", "is required")
	}

	if decision := s.allow(ctx, "auth_login_ip", "auth:login:ip:"+meta.IP, s.cfg.RateLimitLoginIPRPM, time.Minute); !decision.Allowed {
		return AuthResult{}, rateLimitError(decision)
	}
	if decision := s.allow(ctx, "auth_login_email", "auth:login:email:"+HashToken(normalized), s.cfg.RateLimitLoginEmailRPM, time.Minute); !decision.Allowed {
		return AuthResult{}, rateLimitError(decision)
	}

	now := time.Now().UTC()
	user, err := s.q.GetUserByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if h := dummyPasswordHash(); h != "" {
				_, _ = VerifyPassword(password, h)
			}
			return AuthResult{}, invalidCredentialsError()
		}
		return AuthResult{}, s.internalError(ctx, "login_lookup", err)
	}

	ok, err := VerifyPassword(password, user.PasswordHash)
	if err != nil || !ok {
		return AuthResult{}, invalidCredentialsError()
	}
	if user.IsBlocked {
		return AuthResult{}, forbiddenBlockedError()
	}
	if !user.EmailVerifiedAt.Valid {
		s.trySendLoginVerification(ctx, user, now)
		return AuthResult{}, &HTTPError{
			Status:  403,
			Code:    response.CodeEmailNotVerified,
			Message: "email address is not verified",
		}
	}

	ttl := s.cfg.RefreshTokenTTLDefault
	if rememberMe {
		ttl = s.cfg.RefreshTokenTTLRemember
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "login_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)
	session, err := s.issueSession(ctx, qtx, user, ttl, meta, now)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "login_issue_session", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, s.internalError(ctx, "login_commit", err)
	}

	return AuthResult{
		User:             UserDTOFromRow(user),
		AccessToken:      session.accessToken,
		RefreshToken:     session.refreshToken,
		ExpiresIn:        s.expiresInSeconds(),
		RememberMe:       rememberMe,
		RefreshExpiresAt: session.expiresAt,
	}, nil
}

// --- Refresh -----------------------------------------------------------------

// Refresh rotates a refresh token within its family. Reuse of an already
// revoked token revokes the whole family. Rotation never extends the absolute
// expiry of the family.
func (s *Service) Refresh(ctx context.Context, rawRefreshToken string, meta RequestMeta) (AuthResult, error) {
	if rawRefreshToken == "" {
		return AuthResult{}, unauthenticatedError("missing refresh token")
	}

	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "refresh_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	row, err := qtx.GetRefreshTokenByHashForUpdate(ctx, HashToken(rawRefreshToken))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, unauthenticatedError("invalid refresh token")
		}
		return AuthResult{}, s.internalError(ctx, "refresh_lookup", err)
	}

	if row.RevokedAt.Valid {
		if err := qtx.RevokeRefreshTokenFamily(ctx, row.FamilyID); err != nil {
			return AuthResult{}, s.internalError(ctx, "refresh_revoke_reused_family", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return AuthResult{}, s.internalError(ctx, "refresh_commit_revoked_family", err)
		}
		return AuthResult{}, tokenReusedError()
	}

	if !row.ExpiresAt.Valid || !row.ExpiresAt.Time.After(now) {
		return AuthResult{}, unauthenticatedError("refresh token expired")
	}

	user, err := qtx.GetUserByID(ctx, row.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AuthResult{}, unauthenticatedError("invalid refresh token")
		}
		return AuthResult{}, s.internalError(ctx, "refresh_load_user", err)
	}
	if user.IsBlocked {
		return AuthResult{}, forbiddenBlockedError()
	}

	newRawToken, err := GenerateToken()
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "refresh_generate_token", err)
	}
	newTokenID := newUUID()
	userAgent, ip := parseRequestMeta(meta)
	if _, err := qtx.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		ID:                newTokenID,
		UserID:            user.ID,
		TokenHash:         HashToken(newRawToken),
		FamilyID:          row.FamilyID,
		ExpiresAt:         row.ExpiresAt,
		RevokedAt:         pgtype.Timestamptz{},
		ReplacedByTokenID: uuid.NullUUID{},
		UserAgent:         userAgent,
		Ip:                ip,
		LastUsedAt:        pgtype.Timestamptz{},
	}); err != nil {
		return AuthResult{}, s.internalError(ctx, "refresh_create_token", err)
	}

	updated, err := qtx.RotateRefreshToken(ctx, sqlc.RotateRefreshTokenParams{
		ID:                row.ID,
		ReplacedByTokenID: uuid.NullUUID{UUID: newTokenID, Valid: true},
	})
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "refresh_rotate", err)
	}
	if updated != 1 {
		if err := qtx.RevokeRefreshTokenFamily(ctx, row.FamilyID); err != nil {
			return AuthResult{}, s.internalError(ctx, "refresh_revoke_raced_family", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return AuthResult{}, s.internalError(ctx, "refresh_commit_raced_family", err)
		}
		return AuthResult{}, tokenReusedError()
	}

	accessToken, err := s.signer.Sign(user.ID, user.Role, now)
	if err != nil {
		return AuthResult{}, s.internalError(ctx, "refresh_sign_access", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, s.internalError(ctx, "refresh_commit", err)
	}

	return AuthResult{
		User:             UserDTOFromRow(user),
		AccessToken:      accessToken,
		RefreshToken:     newRawToken,
		ExpiresIn:        s.expiresInSeconds(),
		RememberMe:       true,
		RefreshExpiresAt: row.ExpiresAt.Time.UTC(),
	}, nil
}

// --- Logout ------------------------------------------------------------------

// Logout revokes the refresh-token family of the supplied token when it belongs
// to userID. Unknown or foreign tokens are ignored.
func (s *Service) Logout(ctx context.Context, userID uuid.UUID, rawRefreshToken string) error {
	if rawRefreshToken == "" {
		return nil
	}
	row, err := s.q.GetRefreshTokenByHash(ctx, HashToken(rawRefreshToken))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "logout_lookup", err)
	}
	if row.UserID != userID {
		return nil
	}
	if err := s.q.RevokeRefreshTokenFamily(ctx, row.FamilyID); err != nil {
		return s.internalError(ctx, "logout_revoke_family", err)
	}
	return nil
}

// --- Password reset ----------------------------------------------------------

// ForgotPassword always succeeds from the caller's perspective. When the
// account exists, is not blocked and has a usable email, a single-use reset
// token is stored and emailed.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	normalized := NormalizeEmail(email)
	if err := ValidateEmail(normalized); err != nil {
		return fieldValidationError("email", err.Error())
	}

	if decision := s.allow(ctx, "auth_forgot_email", "auth:forgot:email:"+HashToken(normalized), s.cfg.RateLimitForgotEmailPerHour, time.Hour); !decision.Allowed {
		return rateLimitError(decision)
	}

	user, err := s.q.GetUserByEmail(ctx, normalized)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return s.internalError(ctx, "forgot_password_lookup", err)
	}
	if user.IsBlocked {
		return nil
	}

	rawToken, err := GenerateToken()
	if err != nil {
		return s.internalError(ctx, "forgot_password_generate_token", err)
	}
	now := time.Now().UTC()
	if _, err := s.q.CreateAuthActionToken(ctx, sqlc.CreateAuthActionTokenParams{
		ID:        newUUID(),
		UserID:    user.ID,
		Purpose:   actionPurposePasswordReset,
		TokenHash: HashToken(rawToken),
		ExpiresAt: timestamp(now.Add(s.cfg.PasswordResetTTL)),
	}); err != nil {
		return s.internalError(ctx, "forgot_password_create_token", err)
	}

	link := strings.TrimRight(s.cfg.SiteURL, "/") + "/reset-password?token=" + url.QueryEscape(rawToken)
	if s.notifier != nil {
		if err := s.notifier.SendPasswordReset(ctx, user.Email, user.FullName, link, s.cfg.PasswordResetTTL); err != nil {
			s.logger.WarnContext(ctx, "password reset email delivery failed",
				"kind", actionPurposePasswordReset,
				"error_type", fmt.Sprintf("%T", err),
			)
		}
	}
	return nil
}

// ResetPassword consumes a single-use reset token, updates the password and
// revokes all of the user's refresh-token families.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	if strings.TrimSpace(rawToken) == "" {
		return fieldValidationError("token", "reset token is required")
	}
	if err := ValidatePassword(newPassword); err != nil {
		return fieldValidationError("newPassword", err.Error())
	}

	newHash, err := HashPassword(newPassword)
	if err != nil {
		return s.internalError(ctx, "reset_password_hash", err)
	}

	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "reset_password_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	tokenRow, err := qtx.GetAuthActionTokenByHash(ctx, sqlc.GetAuthActionTokenByHashParams{
		TokenHash: HashToken(rawToken),
		Purpose:   actionPurposePasswordReset,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidResetTokenError()
		}
		return s.internalError(ctx, "reset_password_lookup_token", err)
	}
	if tokenRow.UsedAt.Valid || !tokenRow.ExpiresAt.Valid || !tokenRow.ExpiresAt.Time.After(now) {
		return invalidResetTokenError()
	}

	user, err := qtx.GetUserByID(ctx, tokenRow.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidResetTokenError()
		}
		return s.internalError(ctx, "reset_password_load_user", err)
	}

	marked, err := qtx.MarkAuthActionTokenUsed(ctx, tokenRow.ID)
	if err != nil {
		return s.internalError(ctx, "reset_password_mark_token", err)
	}
	if marked != 1 {
		return invalidResetTokenError()
	}
	updated, err := qtx.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID:           user.ID,
		PasswordHash: newHash,
	})
	if err != nil {
		return s.internalError(ctx, "reset_password_update_user", err)
	}
	if updated != 1 {
		return invalidResetTokenError()
	}
	if err := qtx.RevokeAllUserRefreshTokens(ctx, user.ID); err != nil {
		return s.internalError(ctx, "reset_password_revoke_sessions", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "reset_password_commit", err)
	}
	return nil
}

// ChangePassword verifies the current password, updates it and revokes all
// other sessions while keeping the caller's current session family when
// possible.
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, currentPassword, newPassword, rawRefreshToken string) error {
	if currentPassword == "" {
		return fieldValidationError("currentPassword", "is required")
	}
	if err := ValidatePassword(newPassword); err != nil {
		return fieldValidationError("newPassword", err.Error())
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return unauthenticatedError("authentication required")
		}
		return s.internalError(ctx, "change_password_lookup", err)
	}

	ok, err := VerifyPassword(currentPassword, user.PasswordHash)
	if err != nil || !ok {
		return &HTTPError{
			Status:  400,
			Code:    response.CodeValidationError,
			Message: "current password is incorrect",
			Details: []response.Detail{{Field: "currentPassword", Issue: "is incorrect"}},
		}
	}

	newHash, err := HashPassword(newPassword)
	if err != nil {
		return s.internalError(ctx, "change_password_hash", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "change_password_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	updated, err := qtx.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{
		ID:           user.ID,
		PasswordHash: newHash,
	})
	if err != nil {
		return s.internalError(ctx, "change_password_update_user", err)
	}
	if updated != 1 {
		return unauthenticatedError("authentication required")
	}

	keepFamily := false
	var familyID uuid.UUID
	if rawRefreshToken != "" {
		row, lookupErr := qtx.GetRefreshTokenByHash(ctx, HashToken(rawRefreshToken))
		switch {
		case lookupErr == nil:
			if row.UserID == user.ID && !row.RevokedAt.Valid {
				keepFamily = true
				familyID = row.FamilyID
			}
		case errors.Is(lookupErr, pgx.ErrNoRows):
			// Fall back to revoking every session.
		default:
			return s.internalError(ctx, "change_password_lookup_session", lookupErr)
		}
	}
	if keepFamily {
		if err := qtx.RevokeAllUserRefreshTokensExceptFamily(ctx, sqlc.RevokeAllUserRefreshTokensExceptFamilyParams{
			UserID:   user.ID,
			FamilyID: familyID,
		}); err != nil {
			return s.internalError(ctx, "change_password_revoke_other_sessions", err)
		}
	} else {
		if err := qtx.RevokeAllUserRefreshTokens(ctx, user.ID); err != nil {
			return s.internalError(ctx, "change_password_revoke_sessions", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "change_password_commit", err)
	}
	return nil
}

// --- Sessions ----------------------------------------------------------------

// ListSessions returns the user's active refresh-token families, marking the
// one that belongs to rawRefreshToken as current.
func (s *Service) ListSessions(ctx context.Context, userID uuid.UUID, rawRefreshToken string) ([]SessionDTO, error) {
	tokens, err := s.q.ListActiveRefreshTokensByUser(ctx, userID)
	if err != nil {
		return nil, s.internalError(ctx, "list_sessions_query", err)
	}

	currentFamily := uuid.Nil
	if rawRefreshToken != "" {
		row, err := s.q.GetRefreshTokenByHash(ctx, HashToken(rawRefreshToken))
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return nil, s.internalError(ctx, "list_sessions_current_lookup", err)
			}
		} else if row.UserID == userID && !row.RevokedAt.Valid {
			currentFamily = row.FamilyID
		}
	}

	sessions := make([]SessionDTO, 0, len(tokens))
	for _, token := range tokens {
		dto := SessionDTO{
			ID:        token.ID.String(),
			UserAgent: textPointer(token.UserAgent),
			Current:   currentFamily != uuid.Nil && token.FamilyID == currentFamily,
			CreatedAt: formatTime(token.CreatedAt.Time),
		}
		if token.Ip != nil {
			dto.IP = stringPointer(token.Ip.String())
		}
		if token.LastUsedAt.Valid {
			dto.LastUsedAt = stringPointer(formatTime(token.LastUsedAt.Time))
		}
		sessions = append(sessions, dto)
	}
	return sessions, nil
}

// RevokeSession revokes the refresh-token family of one session owned by the
// user. Unknown, expired, revoked or foreign sessions return NOT_FOUND.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	row, err := s.q.GetRefreshTokenByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return sessionNotFoundError()
		}
		return s.internalError(ctx, "revoke_session_lookup", err)
	}
	now := time.Now().UTC()
	if row.UserID != userID || row.RevokedAt.Valid || !row.ExpiresAt.Valid || !row.ExpiresAt.Time.After(now) {
		return sessionNotFoundError()
	}
	if err := s.q.RevokeRefreshTokenFamily(ctx, row.FamilyID); err != nil {
		return s.internalError(ctx, "revoke_session_revoke_family", err)
	}
	return nil
}

// CurrentUser returns the public DTO for a non-blocked user.
func (s *Service) CurrentUser(ctx context.Context, userID uuid.UUID) (UserDTO, error) {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return UserDTO{}, unauthenticatedError("authentication required")
		}
		return UserDTO{}, s.internalError(ctx, "current_user_lookup", err)
	}
	if user.IsBlocked {
		return UserDTO{}, forbiddenBlockedError()
	}
	return UserDTOFromRow(user), nil
}

// --- Cleanup -----------------------------------------------------------------

// CleanupAuthData removes expired/consumed auth rows in a single transaction.
func (s *Service) CleanupAuthData(ctx context.Context) (CleanupResult, error) {
	if s.pool == nil || s.q == nil {
		return CleanupResult{}, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CleanupResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	staleOTPs, err := qtx.DeleteStaleEmailOTPCodes(ctx)
	if err != nil {
		return CleanupResult{}, err
	}
	excessOTPs, err := qtx.DeleteExcessEmailOTPCodes(ctx)
	if err != nil {
		return CleanupResult{}, err
	}
	staleTokens, err := qtx.DeleteStaleAuthActionTokens(ctx)
	if err != nil {
		return CleanupResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		StaleOTPs:         staleOTPs,
		ExcessOTPs:        excessOTPs,
		StaleActionTokens: staleTokens,
	}, nil
}
