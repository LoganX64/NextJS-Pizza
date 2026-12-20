package auth

import (
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	cases := map[string]string{
		"  User@Example.COM ": "user@example.com",
		"a.b+c@sub.domain.in": "a.b+c@sub.domain.in",
		"":                    "",
	}
	for in, want := range cases {
		if got := NormalizeEmail(in); got != want {
			t.Errorf("NormalizeEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateEmail(t *testing.T) {
	valid := []string{
		"user@example.com",
		"first.last+tag@sub.example.co.in",
		"a_b%c-d@ex-ample.com",
		"x@ab.cd",
	}
	for _, email := range valid {
		if err := ValidateEmail(email); err != nil {
			t.Errorf("ValidateEmail(%q) = %v, want nil", email, err)
		}
	}

	invalid := []string{
		"",
		"plainaddress",
		"@example.com",
		"user@",
		"User@Example.com",
		"user@example",
		"user@example.c",
		"user@example..com",
		"user..name@example.com",
		".user@example.com",
		"user.@example.com",
		"user@.example.com",
		"user@example.com.",
		"user@-example.com",
		"user@example-.com",
		"user name@example.com",
		strings.Repeat("a", 243) + "@example.com",
	}
	for _, email := range invalid {
		if err := ValidateEmail(email); err == nil {
			t.Errorf("ValidateEmail(%q) = nil, want error", email)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	valid := []string{
		"abcd1234",
		"Passw0rd!",
		strings.Repeat("a", 199) + "1",
	}
	for _, pw := range valid {
		if err := ValidatePassword(pw); err != nil {
			t.Errorf("ValidatePassword(%q) = %v, want nil", pw, err)
		}
	}

	invalid := []string{
		"",
		"abc1234",
		"abcdefgh",
		"12345678",
		strings.Repeat("a", 200) + "1",
	}
	for _, pw := range invalid {
		err := ValidatePassword(pw)
		if err == nil {
			t.Errorf("ValidatePassword(%q) = nil, want error", pw)
			continue
		}
		if err.Error() != "must be 8 to 200 characters and include a letter and a number" {
			t.Errorf("ValidatePassword(%q) error = %q", pw, err.Error())
		}
	}
}

func TestCleanFullName(t *testing.T) {
	got, err := CleanFullName("  Ada Lovelace  ")
	if err != nil || got != "Ada Lovelace" {
		t.Fatalf("CleanFullName trim = %q, %v", got, err)
	}
	if _, err := CleanFullName("A"); err == nil {
		t.Error("expected error for single-character name")
	}
	if _, err := CleanFullName("   "); err == nil {
		t.Error("expected error for blank name")
	}
	if _, err := CleanFullName(strings.Repeat("a", 121)); err == nil {
		t.Error("expected error for 121-character name")
	}
	if _, err := CleanFullName(strings.Repeat("a", 120)); err != nil {
		t.Errorf("120-character name should be accepted: %v", err)
	}
}

func TestNormalizePhone(t *testing.T) {
	accepted := map[string]string{
		"9800098998":          "+919800098998",
		"+919800098998":       "+919800098998",
		"09800098998":         "+919800098998",
		"919800098998":        "+919800098998",
		"  +91 98000 98998  ": "+919800098998",
		"98000-98998":         "+919800098998",
		"098-000-98998":       "+919800098998",
		"6123456789":          "+916123456789",
		"9198009898":          "+919198009898",
		"  9800098998  ":      "+919800098998",
		"+91-98000-98998":     "+919800098998",
	}
	for in, want := range accepted {
		got, err := NormalizePhone(in)
		if err != nil {
			t.Errorf("NormalizePhone(%q) error: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
	if got, err := NormalizePhone("   "); err != nil || got != "" {
		t.Errorf("NormalizePhone(blank) = %q, %v; want \"\", nil", got, err)
	}

	rejected := []string{
		"5800098998",
		"1234567890",
		"980009899",
		"98000989980",
		"+91980009899",
		"+19800098998",
		"abc",
		"98000 9898a",
		"+1 9800098998",
		"+9198000989989",
		"98000989980",
		"9800098998x",
	}
	for _, in := range rejected {
		if got, err := NormalizePhone(in); err == nil {
			t.Errorf("NormalizePhone(%q) = %q, nil; want error", in, got)
		}
	}
}

func TestGenderAndAvatarHelpers(t *testing.T) {
	for _, g := range []string{"male", "female", "other"} {
		if !ValidateGender(g) {
			t.Errorf("ValidateGender(%q) = false, want true", g)
		}
	}
	for _, g := range []string{"", "Male", "unknown", "prefer-not"} {
		if ValidateGender(g) {
			t.Errorf("ValidateGender(%q) = true, want false", g)
		}
	}

	avatarCases := map[string]string{
		"male":   "male-default",
		"female": "female-default",
		"other":  "neutral-default",
		"":       "neutral-default",
		"x":      "neutral-default",
	}
	for g, want := range avatarCases {
		if got := DefaultAvatarKey(g); got != want {
			t.Errorf("DefaultAvatarKey(%q) = %q, want %q", g, got, want)
		}
	}

	allowed := []string{"male-default", "female-default", "neutral-default"}
	if !AvatarKeyAllowed("male-default", allowed) {
		t.Error("expected male-default to be allowed")
	}
	if AvatarKeyAllowed("custom-upload", allowed) {
		t.Error("expected unknown avatar key to be rejected")
	}
	if AvatarKeyAllowed("", nil) {
		t.Error("expected empty key with no allowlist to be rejected")
	}
}
