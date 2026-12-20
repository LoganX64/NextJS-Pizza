package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNewTokenSignerValidation(t *testing.T) {
	if _, err := NewTokenSigner("", time.Minute); err == nil {
		t.Fatal("expected error for empty secret")
	}
	if _, err := NewTokenSigner("secret", 0); err == nil {
		t.Fatal("expected error for zero ttl")
	}
	if _, err := NewTokenSigner("secret", -time.Second); err == nil {
		t.Fatal("expected error for negative ttl")
	}
	signer, err := NewTokenSigner("short", 5*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner short secret: %v", err)
	}
	if signer.TTL() != 5*time.Minute {
		t.Fatalf("TTL() = %v, want %v", signer.TTL(), 5*time.Minute)
	}
}

func TestTokenSignAndParseRoundTrip(t *testing.T) {
	signer, err := NewTokenSigner("top-secret-signing-key", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	userID := uuid.New()
	now := time.Now().Truncate(time.Second)
	token, err := signer.Sign(userID, "admin", now)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT segments, got %d", len(parts))
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode header: %v", err)
	}
	var header map[string]string
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	if header["alg"] != "HS256" || header["typ"] != "JWT" {
		t.Fatalf("unexpected header: %v", header)
	}
	if strings.Contains(token, "=") {
		t.Fatal("token must use unpadded base64url")
	}

	claims, err := signer.Parse(token, now)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if claims.Subject != userID.String() {
		t.Errorf("Subject = %q, want %q", claims.Subject, userID.String())
	}
	if claims.Role != "admin" {
		t.Errorf("Role = %q, want admin", claims.Role)
	}
	if claims.IssuedAt != now.Unix() {
		t.Errorf("IssuedAt = %d, want %d", claims.IssuedAt, now.Unix())
	}
	if claims.ExpiresAt != now.Add(15*time.Minute).Unix() {
		t.Errorf("ExpiresAt = %d, want %d", claims.ExpiresAt, now.Add(15*time.Minute).Unix())
	}
	if _, err := uuid.Parse(claims.ID); err != nil || claims.ID == "" {
		t.Errorf("ID = %q, want valid UUID", claims.ID)
	}

	token2, err := signer.Sign(userID, "admin", now)
	if err != nil {
		t.Fatalf("Sign second: %v", err)
	}
	if token == token2 {
		t.Fatal("expected unique jti/token for each sign")
	}
}

func TestTokenParseExpired(t *testing.T) {
	signer, err := NewTokenSigner("top-secret-signing-key", time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	now := time.Unix(1_700_000_000, 0)
	token, err := signer.Sign(uuid.New(), "user", now)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	_, err = signer.Parse(token, now.Add(time.Minute))
	if !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("expected ErrExpiredToken at expiry boundary, got %v", err)
	}
	_, err = signer.Parse(token, now.Add(2*time.Minute))
	if !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
	_, err = signer.Parse(token, now.Add(59*time.Second))
	if err != nil {
		t.Fatalf("expected token valid before expiry, got %v", err)
	}
}

func TestTokenParseTampering(t *testing.T) {
	signer, err := NewTokenSigner("top-secret-signing-key", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	now := time.Unix(1_700_000_000, 0)
	token, err := signer.Sign(uuid.New(), "user", now)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	parts := strings.Split(token, ".")

	// Tampered payload.
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	claims.Role = "admin"
	altered, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal altered payload: %v", err)
	}
	tamperedPayload := parts[0] + "." + base64.RawURLEncoding.EncodeToString(altered) + "." + parts[2]
	if _, err := signer.Parse(tamperedPayload, now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("tampered payload: expected ErrInvalidToken, got %v", err)
	}

	// Tampered signature.
	sig := []byte(parts[2])
	if sig[0] == 'A' {
		sig[0] = 'B'
	} else {
		sig[0] = 'A'
	}
	if _, err := signer.Parse(parts[0]+"."+parts[1]+"."+string(sig), now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("tampered signature: expected ErrInvalidToken, got %v", err)
	}

	// Tampered header.
	headerBytes, _ := base64.RawURLEncoding.DecodeString(parts[0])
	var header map[string]string
	_ = json.Unmarshal(headerBytes, &header)
	header["typ"] = "AT+JWT"
	newHeader, _ := json.Marshal(header)
	if _, err := signer.Parse(base64.RawURLEncoding.EncodeToString(newHeader)+"."+parts[1]+"."+parts[2], now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("tampered header: expected ErrInvalidToken, got %v", err)
	}
}

func TestTokenParseRejectsAlgNoneAndMalformed(t *testing.T) {
	signer, err := NewTokenSigner("top-secret-signing-key", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	now := time.Unix(1_700_000_000, 0)

	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload := enc.EncodeToString([]byte(`{"sub":"` + uuid.NewString() + `","role":"admin","iat":1700000000,"exp":1700000900,"jti":"` + uuid.NewString() + `"}`))
	noneToken := header + "." + payload + "."
	if _, err := signer.Parse(noneToken, now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("alg none: expected ErrInvalidToken, got %v", err)
	}
	noneToken2 := header + "." + payload + ".AAAA"
	if _, err := signer.Parse(noneToken2, now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("alg none with sig: expected ErrInvalidToken, got %v", err)
	}

	malformed := []string{
		"",
		"abc",
		"a.b",
		"a.b.c.d",
		"!!!.!!!.!!!",
		"e30.e30.e30",
	}
	for _, tok := range malformed {
		if _, err := signer.Parse(tok, now); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("malformed token %q: expected ErrInvalidToken, got %v", tok, err)
		}
	}

	// Valid structure and signature but non-JSON payload.
	validHeader := enc.EncodeToString([]byte(jwtHeader))
	badPayload := enc.EncodeToString([]byte("not-json"))
	badPayloadToken := validHeader + "." + badPayload + "." + enc.EncodeToString(signer.sign(validHeader+"."+badPayload))
	if _, err := signer.Parse(badPayloadToken, now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("non-JSON payload: expected ErrInvalidToken, got %v", err)
	}
}

func TestTokenParseWrongSecret(t *testing.T) {
	signer, err := NewTokenSigner("top-secret-signing-key", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	other, err := NewTokenSigner("a-completely-different-secret", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner other: %v", err)
	}
	now := time.Unix(1_700_000_000, 0)
	token, err := signer.Sign(uuid.New(), "user", now)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if _, err := other.Parse(token, now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong secret: expected ErrInvalidToken, got %v", err)
	}
}

func TestTokenParseClaimValidation(t *testing.T) {
	signer, err := NewTokenSigner("top-secret-signing-key", 15*time.Minute)
	if err != nil {
		t.Fatalf("NewTokenSigner: %v", err)
	}
	now := time.Unix(1_700_000_000, 0)
	valid := Claims{
		Subject:   uuid.NewString(),
		Role:      "user",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(15 * time.Minute).Unix(),
		ID:        uuid.NewString(),
	}

	encode := func(headerJSON string, c Claims) string {
		enc := base64.RawURLEncoding
		h := enc.EncodeToString([]byte(headerJSON))
		p := enc.EncodeToString(mustJSON(t, c))
		return h + "." + p + "." + enc.EncodeToString(signer.sign(h+"."+p))
	}

	// Header without typ is accepted.
	if _, err := signer.Parse(encode(`{"alg":"HS256"}`, valid), now); err != nil {
		t.Fatalf("header without typ should be accepted: %v", err)
	}
	// Wrong typ is rejected.
	if _, err := signer.Parse(encode(`{"alg":"HS256","typ":"refresh"}`, valid), now); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("wrong typ: expected ErrInvalidToken, got %v", err)
	}

	cases := map[string]func(*Claims){
		"missing subject": func(c *Claims) { c.Subject = "" },
		"invalid subject": func(c *Claims) { c.Subject = "not-a-uuid" },
		"empty role":      func(c *Claims) { c.Role = "" },
		"empty jti":       func(c *Claims) { c.ID = "" },
		"zero iat":        func(c *Claims) { c.IssuedAt = 0 },
		"negative exp":    func(c *Claims) { c.ExpiresAt = -1 },
		"future iat":      func(c *Claims) { c.IssuedAt = now.Unix() + 61 },
	}
	for name, mutate := range cases {
		c := valid
		mutate(&c)
		if _, err := signer.Parse(encode(jwtHeader, c), now); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: expected ErrInvalidToken, got %v", name, err)
		}
	}

	// iat up to 60s in the future is tolerated.
	c := valid
	c.IssuedAt = now.Unix() + 60
	if _, err := signer.Parse(encode(jwtHeader, c), now); err != nil {
		t.Fatalf("iat exactly now+60s should be accepted: %v", err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}
