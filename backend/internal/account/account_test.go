package account

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

func newValidationService() *Service {
	return &Service{cfg: &config.Config{
		AvatarKeys: []string{"neutral-default", "male-default", "female-default"},
	}}
}

func expectValidationError(t *testing.T, err error, field string) []response.Detail {
	t.Helper()
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error = %v, want *HTTPError", err)
	}
	if httpErr.Status != http.StatusBadRequest || httpErr.Code != response.CodeValidationError {
		t.Errorf("status/code = %d/%s, want 400/%s", httpErr.Status, httpErr.Code, response.CodeValidationError)
	}
	if field == "" {
		if httpErr.Message != "at least one field is required" {
			t.Errorf("message = %q, want at least one field is required", httpErr.Message)
		}
		return httpErr.Details
	}
	for _, d := range httpErr.Details {
		if d.Field == field && d.Issue != "" {
			return httpErr.Details
		}
	}
	t.Errorf("details = %+v, want field %q", httpErr.Details, field)
	return httpErr.Details
}

func TestNewServiceDependencies(t *testing.T) {
	if _, err := NewService(nil, nil, nil); err == nil {
		t.Error("NewService(nil cfg) error = nil, want error")
	}
	if _, err := NewService(&config.Config{}, nil, nil); err == nil {
		t.Error("NewService(nil pool) error = nil, want error")
	}
	svc, err := NewService(&config.Config{}, nil, &pgxpool.Pool{})
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	if svc.logger != slog.Default() {
		t.Error("NewService(nil logger) did not fall back to slog.Default()")
	}
}

func TestUpdateProfileValidation(t *testing.T) {
	svc := newValidationService()
	cases := []struct {
		name  string
		input UpdateProfileInput
		field string
	}{
		{"empty", UpdateProfileInput{}, ""},
		{"null full name", UpdateProfileInput{FullName: json.RawMessage("null")}, "fullName"},
		{"short full name", UpdateProfileInput{FullName: json.RawMessage(`"A"`)}, "fullName"},
		{"non-string full name", UpdateProfileInput{FullName: json.RawMessage("12")}, "fullName"},
		{"invalid phone", UpdateProfileInput{Phone: json.RawMessage(`"12345"`)}, "phone"},
		{"non-string phone", UpdateProfileInput{Phone: json.RawMessage("true")}, "phone"},
		{"invalid gender", UpdateProfileInput{Gender: json.RawMessage(`"robot"`)}, "gender"},
		{"empty gender", UpdateProfileInput{Gender: json.RawMessage(`""`)}, "gender"},
		{"non-string gender", UpdateProfileInput{Gender: json.RawMessage("1")}, "gender"},
		{"null avatar", UpdateProfileInput{AvatarKey: json.RawMessage("null")}, "avatarKey"},
		{"unknown avatar", UpdateProfileInput{AvatarKey: json.RawMessage(`"vip"`)}, "avatarKey"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UpdateProfile(context.Background(), uuid.New(), tc.input)
			expectValidationError(t, err, tc.field)
		})
	}

	t.Run("collects multiple field details", func(t *testing.T) {
		_, err := svc.UpdateProfile(context.Background(), uuid.New(), UpdateProfileInput{
			FullName:  json.RawMessage(`"A"`),
			Gender:    json.RawMessage(`"robot"`),
			AvatarKey: json.RawMessage(`"vip"`),
		})
		details := expectValidationError(t, err, "fullName")
		if len(details) != 3 {
			t.Errorf("details count = %d, want 3 (%+v)", len(details), details)
		}
	})
}

func TestUpdatePreferencesValidation(t *testing.T) {
	svc := newValidationService()
	cases := []struct {
		name  string
		input PreferencesInput
		field string
	}{
		{"empty", PreferencesInput{}, ""},
		{"null language", PreferencesInput{Language: json.RawMessage("null")}, "language"},
		{"unknown language", PreferencesInput{Language: json.RawMessage(`"french"`)}, "language"},
		{"uppercase language", PreferencesInput{Language: json.RawMessage(`"English"`)}, "language"},
		{"non-string language", PreferencesInput{Language: json.RawMessage("42")}, "language"},
		{"null notifications", PreferencesInput{NotificationsEnabled: json.RawMessage("null")}, "notificationsEnabled"},
		{"string notifications", PreferencesInput{NotificationsEnabled: json.RawMessage(`"true"`)}, "notificationsEnabled"},
		{"number notifications", PreferencesInput{NotificationsEnabled: json.RawMessage("1")}, "notificationsEnabled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.UpdatePreferences(context.Background(), uuid.New(), tc.input)
			expectValidationError(t, err, tc.field)
		})
	}

	t.Run("collects multiple field details", func(t *testing.T) {
		_, err := svc.UpdatePreferences(context.Background(), uuid.New(), PreferencesInput{
			NotificationsEnabled: json.RawMessage(`"yes"`),
			Language:             json.RawMessage(`"french"`),
		})
		details := expectValidationError(t, err, "language")
		if len(details) != 2 {
			t.Errorf("details count = %d, want 2 (%+v)", len(details), details)
		}
	})
}

func TestDeleteAccountPasswordValidation(t *testing.T) {
	svc := newValidationService()
	cases := []struct {
		name  string
		input DeleteAccountInput
	}{
		{"missing", DeleteAccountInput{}},
		{"null", DeleteAccountInput{Password: json.RawMessage("null")}},
		{"empty", DeleteAccountInput{Password: json.RawMessage(`""`)}},
		{"non-string", DeleteAccountInput{Password: json.RawMessage("42")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := svc.DeleteAccount(context.Background(), uuid.New(), tc.input)
			expectValidationError(t, err, "password")
		})
	}
}

func TestDecodeJSONStrict(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		field   string
		wantErr bool
	}{
		{name: "valid", body: `{"fullName":"Test User","phone":null}`},
		{name: "empty object", body: `{}`},
		{name: "empty body", body: ``, wantErr: true},
		{name: "malformed", body: `{"fullName":`, wantErr: true},
		{name: "trailing", body: `{"fullName":"Test User"}{"x":1}`, wantErr: true},
		{name: "not an object", body: `[]`, wantErr: true},
		{name: "unknown email", body: `{"email":"other@example.com"}`, field: "email", wantErr: true},
		{name: "unknown role", body: `{"role":"admin"}`, field: "role", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", strings.NewReader(tc.body))
			var dst UpdateProfileInput
			err := decodeJSON(c, &dst)
			if !tc.wantErr {
				if err != nil {
					t.Fatalf("decodeJSON() error = %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("decodeJSON() error = nil, want validation error")
			}
			if err.Status != http.StatusBadRequest || err.Code != response.CodeValidationError {
				t.Errorf("status/code = %d/%s, want 400/%s", err.Status, err.Code, response.CodeValidationError)
			}
			if tc.field == "" {
				return
			}
			for _, d := range err.Details {
				if d.Field == tc.field {
					return
				}
			}
			t.Errorf("details = %+v, want field %q", err.Details, tc.field)
		})
	}
}

func TestHandlersRequireAuthenticatedUser(t *testing.T) {
	h := NewHandler(newValidationService())
	cases := []struct {
		name string
		call func(*gin.Context)
	}{
		{"GetMe", h.GetMe},
		{"UpdateMe", h.UpdateMe},
		{"UpdatePreferences", h.UpdatePreferences},
		{"DeleteMe", h.DeleteMe},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPatch, "/api/v1/users/me", strings.NewReader(`{}`))
			tc.call(c)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			var env response.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if env.Error.Code != response.CodeUnauthenticated {
				t.Errorf("code = %q, want %s", env.Error.Code, response.CodeUnauthenticated)
			}
		})
	}
}
