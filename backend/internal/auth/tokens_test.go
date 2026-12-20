package auth

import (
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
)

func TestGenerateOTPFormatAndDistribution(t *testing.T) {
	digits := regexp.MustCompile(`^[0-9]{6}$`)
	seen := make(map[string]struct{})
	leadingCounts := make(map[byte]int)
	for i := 0; i < 500; i++ {
		code, err := GenerateOTP()
		if err != nil {
			t.Fatalf("GenerateOTP: %v", err)
		}
		if !digits.MatchString(code) {
			t.Fatalf("GenerateOTP returned non-6-digit code %q", code)
		}
		if strings.Count(code, code[:1]) == len(code) {
			t.Fatalf("GenerateOTP returned degenerate code %q", code)
		}
		seen[code] = struct{}{}
		leadingCounts[code[0]]++
	}
	if len(seen) < 490 {
		t.Fatalf("expected nearly all 500 OTPs to be unique, got %d", len(seen))
	}
	if len(leadingCounts) < 9 {
		t.Fatalf("expected leading digits to vary, got %d distinct values", len(leadingCounts))
	}
}

func TestGenerateTokenFormatAndUniqueness(t *testing.T) {
	allowed := regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	seen := make(map[string]struct{})
	for i := 0; i < 100; i++ {
		token, err := GenerateToken()
		if err != nil {
			t.Fatalf("GenerateToken: %v", err)
		}
		if len(token) != 43 {
			t.Fatalf("expected 43-character token, got %d (%q)", len(token), token)
		}
		if !allowed.MatchString(token) {
			t.Fatalf("token contains non-base64url characters: %q", token)
		}
		raw, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || len(raw) != 32 {
			t.Fatalf("token is not 256-bit raw base64url: len=%d err=%v", len(raw), err)
		}
		if _, dup := seen[token]; dup {
			t.Fatalf("duplicate token generated: %q", token)
		}
		seen[token] = struct{}{}
	}
}

func TestHashes(t *testing.T) {
	if got := HashOTP("123456"); got != "8d969eef6ecad3c29a3a629280e686cf0c3f5d5a86aff3ca12020c923adc6c92" {
		t.Fatalf("unexpected HashOTP: %q", got)
	}
	if got := HashToken("abc"); got != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("unexpected HashToken: %q", got)
	}
	otpHashA, otpHashB := HashOTP("000000"), HashOTP("000000")
	if otpHashA != otpHashB {
		t.Fatal("HashOTP is not deterministic")
	}
	tokenHashA, tokenHashB := HashToken("tok"), HashToken("tok")
	if tokenHashA != tokenHashB {
		t.Fatal("HashToken is not deterministic")
	}
	if HashToken("tok") != strings.ToLower(HashToken("tok")) || len(HashToken("tok")) != 64 {
		t.Fatal("expected lowercase 64-character hex digest")
	}
	if HashOTP("123456") == HashOTP("654321") {
		t.Fatal("different OTPs must not hash equally")
	}
}

func TestConstantTimeEqual(t *testing.T) {
	if !ConstantTimeEqual("same-value", "same-value") {
		t.Fatal("expected equal strings to compare equal")
	}
	if ConstantTimeEqual("same-value", "same-valuE") {
		t.Fatal("expected differing strings to compare unequal")
	}
	if ConstantTimeEqual("short", "longer-value") {
		t.Fatal("expected strings of differing lengths to compare unequal")
	}
}
