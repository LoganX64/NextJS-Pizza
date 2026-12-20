package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Claims is the payload carried by an access token.
type Claims struct {
	Subject   string `json:"sub"`
	Role      string `json:"role"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	ID        string `json:"jti"`
}

var (
	// ErrInvalidToken is returned for malformed, tampered, or otherwise
	// unacceptable tokens.
	ErrInvalidToken = errors.New("invalid token")
	// ErrExpiredToken is returned when a token's exp claim is in the past.
	ErrExpiredToken = errors.New("token expired")
)

const jwtHeader = `{"alg":"HS256","typ":"JWT"}`

// TokenSigner signs and verifies HS256 JWTs with a fixed TTL.
type TokenSigner struct {
	secret []byte
	ttl    time.Duration
}

// NewTokenSigner constructs a TokenSigner. The secret must be non-empty and
// the TTL must be positive.
func NewTokenSigner(secret string, ttl time.Duration) (*TokenSigner, error) {
	if secret == "" {
		return nil, errors.New("token secret must not be empty")
	}
	if ttl <= 0 {
		return nil, errors.New("token ttl must be positive")
	}
	return &TokenSigner{secret: []byte(secret), ttl: ttl}, nil
}

// TTL returns the configured token lifetime.
func (s *TokenSigner) TTL() time.Duration {
	return s.ttl
}

// Sign creates an HS256 JWT for the given user and role, issued at now.
func (s *TokenSigner) Sign(userID uuid.UUID, role string, now time.Time) (string, error) {
	jti, err := uuid.NewV7()
	var tokenID string
	if err != nil {
		tokenID = uuid.NewString()
	} else {
		tokenID = jti.String()
	}
	claims := Claims{
		Subject:   userID.String(),
		Role:      role,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(s.ttl).Unix(),
		ID:        tokenID,
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal token claims: %w", err)
	}
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString([]byte(jwtHeader)) + "." + enc.EncodeToString(payload)
	sig := s.sign(signingInput)
	return signingInput + "." + enc.EncodeToString(sig), nil
}

// Parse verifies a token's structure, algorithm, and signature, then validates
// its claims against now. It returns ErrExpiredToken when the token has expired
// and ErrInvalidToken for any other rejection.
func (s *TokenSigner) Parse(token string, now time.Time) (Claims, error) {
	var claims Claims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, fmt.Errorf("%w: malformed token", ErrInvalidToken)
	}
	enc := base64.RawURLEncoding
	headerBytes, err := enc.DecodeString(parts[0])
	if err != nil {
		return claims, fmt.Errorf("%w: invalid header encoding", ErrInvalidToken)
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return claims, fmt.Errorf("%w: invalid header", ErrInvalidToken)
	}
	if header.Alg != "HS256" {
		return claims, fmt.Errorf("%w: unsupported algorithm", ErrInvalidToken)
	}
	if header.Typ != "" && header.Typ != "JWT" {
		return claims, fmt.Errorf("%w: unexpected token type", ErrInvalidToken)
	}
	sig, err := enc.DecodeString(parts[2])
	if err != nil || len(sig) != sha256.Size {
		return claims, fmt.Errorf("%w: invalid signature encoding", ErrInvalidToken)
	}
	expected := s.sign(parts[0] + "." + parts[1])
	if subtle.ConstantTimeCompare(sig, expected) != 1 {
		return claims, fmt.Errorf("%w: signature mismatch", ErrInvalidToken)
	}
	payloadBytes, err := enc.DecodeString(parts[1])
	if err != nil {
		return claims, fmt.Errorf("%w: invalid payload encoding", ErrInvalidToken)
	}
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return claims, fmt.Errorf("%w: invalid claims", ErrInvalidToken)
	}
	if _, err := uuid.Parse(claims.Subject); err != nil {
		return Claims{}, fmt.Errorf("%w: invalid subject", ErrInvalidToken)
	}
	if claims.Role == "" {
		return Claims{}, fmt.Errorf("%w: missing role", ErrInvalidToken)
	}
	if claims.ID == "" {
		return Claims{}, fmt.Errorf("%w: missing token id", ErrInvalidToken)
	}
	if claims.IssuedAt <= 0 || claims.ExpiresAt <= 0 {
		return Claims{}, fmt.Errorf("%w: invalid timestamps", ErrInvalidToken)
	}
	if now.Unix() >= claims.ExpiresAt {
		return Claims{}, fmt.Errorf("%w: expired at %d", ErrExpiredToken, claims.ExpiresAt)
	}
	if claims.IssuedAt > now.Unix()+60 {
		return Claims{}, fmt.Errorf("%w: issued in the future", ErrInvalidToken)
	}
	return claims, nil
}

func (s *TokenSigner) sign(signingInput string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(signingInput))
	return mac.Sum(nil)
}
