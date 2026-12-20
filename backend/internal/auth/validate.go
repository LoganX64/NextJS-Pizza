package auth

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

var emailPattern = regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}$`)

// NormalizeEmail trims surrounding whitespace and lowercases an email address.
func NormalizeEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidateEmail validates an already-normalized email address.
func ValidateEmail(email string) error {
	if email == "" || len(email) > 254 {
		return errors.New("email address is invalid")
	}
	if !emailPattern.MatchString(email) {
		return errors.New("email address is invalid")
	}
	if strings.Contains(email, "..") {
		return errors.New("email address is invalid")
	}
	at := strings.IndexByte(email, '@')
	local, domain := email[:at], email[at+1:]
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") {
		return errors.New("email address is invalid")
	}
	if strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return errors.New("email address is invalid")
	}
	for _, label := range strings.Split(domain, ".") {
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return errors.New("email address is invalid")
		}
	}
	return nil
}

// ValidatePassword enforces the minimum password policy.
func ValidatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	hasLetter := false
	hasDigit := false
	for _, r := range password {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			hasLetter = true
		case r >= '0' && r <= '9':
			hasDigit = true
		}
	}
	if n < 8 || n > 200 || !hasLetter || !hasDigit {
		return errors.New("must be 8 to 200 characters and include a letter and a number")
	}
	return nil
}

// CleanFullName trims and validates a full name.
func CleanFullName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(name)
	if n < 2 || n > 120 {
		return "", errors.New("full name must be between 2 and 120 characters")
	}
	return name, nil
}

// NormalizePhone accepts Indian mobile numbers in common formats and returns
// them in E.164 form (+91XXXXXXXXXX). An empty trimmed input returns "", nil.
func NormalizePhone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	cleaned := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, trimmed)

	var digits string
	switch {
	case len(cleaned) == 10:
		digits = cleaned
	case strings.HasPrefix(cleaned, "+91") && len(cleaned) == 13:
		digits = cleaned[3:]
	case strings.HasPrefix(cleaned, "91") && len(cleaned) == 12:
		digits = cleaned[2:]
	case strings.HasPrefix(cleaned, "0") && len(cleaned) == 11:
		digits = cleaned[1:]
	default:
		return "", errors.New("phone number must be a valid 10-digit Indian mobile number")
	}
	if len(digits) != 10 {
		return "", errors.New("phone number must be a valid 10-digit Indian mobile number")
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return "", errors.New("phone number must be a valid 10-digit Indian mobile number")
		}
	}
	if digits[0] < '6' || digits[0] > '9' {
		return "", errors.New("phone number must be a valid 10-digit Indian mobile number")
	}
	return "+91" + digits, nil
}

// ValidateGender reports whether gender is one of the accepted values.
func ValidateGender(gender string) bool {
	switch gender {
	case "male", "female", "other":
		return true
	default:
		return false
	}
}

// DefaultAvatarKey returns the default avatar key for a gender.
func DefaultAvatarKey(gender string) string {
	switch gender {
	case "male":
		return "male-default"
	case "female":
		return "female-default"
	default:
		return "neutral-default"
	}
}

// AvatarKeyAllowed reports whether key is present in the allowed list.
func AvatarKeyAllowed(key string, allowed []string) bool {
	for _, candidate := range allowed {
		if key == candidate {
			return true
		}
	}
	return false
}
