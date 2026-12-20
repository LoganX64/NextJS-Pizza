package testutil

import (
	"strings"
	"testing"
)

func TestValidateTestDatabaseURL(t *testing.T) {
	valid := []string{
		"postgres://pizzaiolo:pizzaiolo@localhost:5432/pizzaiolo_test?sslmode=disable",
		"postgresql://user:pass@127.0.0.1:5432/other_test",
	}
	for _, raw := range valid {
		if err := ValidateTestDatabaseURL(raw); err != nil {
			t.Errorf("ValidateTestDatabaseURL(%q) = %v, want nil", raw, err)
		}
	}

	invalid := []string{
		"postgres://pizzaiolo:pizzaiolo@localhost:5432/pizzaiolo?sslmode=disable",
		"postgres://pizzaiolo:pizzaiolo@localhost:5432/pizzaiolo_test2",
		"postgres://pizzaiolo:pizzaiolo@localhost:5432/_test",
		"postgres://pizzaiolo:pizzaiolo@localhost:5432/",
		"mysql://user:pass@localhost:3306/pizzaiolo_test",
		"postgres:///pizzaiolo_test",
		"not a url",
	}
	for _, raw := range invalid {
		err := ValidateTestDatabaseURL(raw)
		if err == nil {
			t.Errorf("ValidateTestDatabaseURL(%q) = nil, want error", raw)
			continue
		}
		if strings.Contains(raw, "pizzaiolo?") && !strings.Contains(err.Error(), "_test") {
			t.Errorf("error should explain _test requirement: %v", err)
		}
	}
}

func TestValidateTestRedisURL(t *testing.T) {
	valid := []string{
		"redis://localhost:6379/15",
		"rediss://user:pass@redis.example.com:6380/3",
	}
	for _, raw := range valid {
		if err := ValidateTestRedisURL(raw); err != nil {
			t.Errorf("ValidateTestRedisURL(%q) = %v, want nil", raw, err)
		}
	}

	invalid := []string{
		"redis://localhost:6379/0",
		"redis://localhost:6379",
		"http://localhost:6379/15",
		"not a url",
	}
	for _, raw := range invalid {
		if err := ValidateTestRedisURL(raw); err == nil {
			t.Errorf("ValidateTestRedisURL(%q) = nil, want error", raw)
		}
	}
}
