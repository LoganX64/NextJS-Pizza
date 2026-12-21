package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

type m4AccUser struct {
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

type m4AccRegisterData struct {
	User                     m4AccUser `json:"user"`
	VerificationRequired     bool      `json:"verificationRequired"`
	ResendAvailableInSeconds int       `json:"resendAvailableInSeconds"`
}

type m4AccDBUser struct {
	ID                   uuid.UUID
	Email                string
	FullName             string
	Phone                *string
	Gender               *string
	AvatarKey            string
	DeletedAt            *time.Time
	Language             string
	NotificationsEnabled bool
}

func m4AccStrPtr(v string) *string { return &v }

func m4AccStrVal(v *string) string {
	if v == nil {
		return "<null>"
	}
	return *v
}

func m4AccDecodeUser(t *testing.T, w *httptest.ResponseRecorder) m4AccUser {
	t.Helper()
	var env struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode user envelope: %v (status=%d body=%q)", err, w.Code, w.Body.String())
	}
	if len(env.Data) == 0 {
		t.Fatalf("response has no data object (status=%d body=%q)", w.Code, w.Body.String())
	}
	want := []string{
		"id", "fullName", "email", "phone", "gender", "avatarKey",
		"role", "emailVerified", "language", "notificationsEnabled", "createdAt",
	}
	for _, key := range want {
		if _, ok := env.Data[key]; !ok {
			t.Errorf("user payload missing %q (body=%q)", key, w.Body.String())
		}
	}
	if len(env.Data) != len(want) {
		for key := range env.Data {
			found := false
			for _, wkey := range want {
				if key == wkey {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("user payload has unexpected field %q (body=%q)", key, w.Body.String())
			}
		}
	}
	var wrapped struct {
		Data m4AccUser `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &wrapped); err != nil {
		t.Fatalf("decode user payload: %v (body=%q)", err, w.Body.String())
	}
	return wrapped.Data
}

func m4AccDecodeRegister(t *testing.T, w *httptest.ResponseRecorder) m4AccRegisterData {
	t.Helper()
	var data m4AccRegisterData
	m3DecodeData(t, w, &data)
	return data
}

func m4AccDBUserRow(t *testing.T, app *m3App, id uuid.UUID) m4AccDBUser {
	t.Helper()
	var row m4AccDBUser
	var phone, gender pgtype.Text
	var deleted pgtype.Timestamptz
	err := app.pool.QueryRow(context.Background(), `
		SELECT id, email::text, full_name, phone, gender, avatar_key, deleted_at, language, notifications_enabled
		FROM users
		WHERE id = $1`, id).Scan(
		&row.ID, &row.Email, &row.FullName, &phone, &gender, &row.AvatarKey,
		&deleted, &row.Language, &row.NotificationsEnabled,
	)
	if err != nil {
		t.Fatalf("load user %s: %v", id, err)
	}
	if phone.Valid {
		row.Phone = m4AccStrPtr(phone.String)
	}
	if gender.Valid {
		row.Gender = m4AccStrPtr(gender.String)
	}
	if deleted.Valid {
		ts := deleted.Time
		row.DeletedAt = &ts
	}
	return row
}

func m4AccMustDetail(t *testing.T, env response.ErrorResponse, field string) response.Detail {
	t.Helper()
	for _, d := range env.Error.Details {
		if d.Field == field {
			if strings.TrimSpace(d.Issue) == "" {
				t.Errorf("error detail for %q has an empty issue", field)
			}
			return d
		}
	}
	t.Fatalf("error details missing field %q: %+v", field, env.Error.Details)
	return response.Detail{}
}

func m4AccExpectOKUser(t *testing.T, w *httptest.ResponseRecorder) m4AccUser {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	return m4AccDecodeUser(t, w)
}

func m4AccExpectValidationField(t *testing.T, w *httptest.ResponseRecorder, field string) response.ErrorResponse {
	t.Helper()
	env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
	m4AccMustDetail(t, env, field)
	return env
}

func m4AccBaseRegisterPayload(email, password string) map[string]any {
	return map[string]any{
		"fullName": "Test Customer",
		"email":    email,
		"password": password,
	}
}

func m4AccRegister(t *testing.T, app *m3App, payload map[string]any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	m3FlushRateLimits(t, app)
	return app.do(t, http.MethodPost, "/api/v1/auth/register", payload, opts...)
}

func m4AccVerifyLastOTP(t *testing.T, app *m3App, email string, wantOTPs int) m3AuthData {
	t.Helper()
	app.notifier.WaitOTPs(t, wantOTPs)
	code := app.notifier.LastOTP(t).Code
	w := verifyEmail(t, app, email, code)
	if w.Code != http.StatusOK {
		t.Fatalf("verify-email %s: status = %d, body=%q", email, w.Code, w.Body.String())
	}
	var data m3AuthData
	m3DecodeData(t, w, &data)
	data.RefreshToken = refreshCookie(t, w).Value
	return data
}

func m4AccGetMe(t *testing.T, app *m3App, token string) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodGet, "/api/v1/users/me", nil, withBearer(token))
}

func m4AccPatchMe(t *testing.T, app *m3App, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPatch, "/api/v1/users/me", body, withBearer(token))
}

func m4AccPatchPrefs(t *testing.T, app *m3App, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPatch, "/api/v1/users/me/preferences", body, withBearer(token))
}

func m4AccFetchPersisted(t *testing.T, app *m3App, userID uuid.UUID, token string) (m4AccUser, m4AccDBUser) {
	t.Helper()
	w := m4AccGetMe(t, app, token)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /users/me status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	return m4AccDecodeUser(t, w), m4AccDBUserRow(t, app, userID)
}

func TestM4AccountAnonymousAccessAndRetiredAvatar(t *testing.T) {
	app := newM3App(t, nil)

	authVariants := []struct {
		name string
		opt  m3Opt
	}{
		{"no token", nil},
		{"malformed bearer", withBearer("not-a-jwt")},
		{"wrong scheme", withHeader("Authorization", "Token abc.def.ghi")},
		{"empty bearer", withHeader("Authorization", "Bearer ")},
	}
	requests := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"GET /users/me", http.MethodGet, "/api/v1/users/me", nil},
		{"PATCH /users/me", http.MethodPatch, "/api/v1/users/me", map[string]any{"fullName": "Asha Rao"}},
		{"PATCH /users/me/preferences", http.MethodPatch, "/api/v1/users/me/preferences", map[string]any{"notificationsEnabled": false}},
		{"DELETE /users/me", http.MethodDelete, "/api/v1/users/me", map[string]any{"password": "Pizza1234"}},
	}
	for _, req := range requests {
		for _, auth := range authVariants {
			t.Run(req.name+"/"+auth.name, func(t *testing.T) {
				var opts []m3Opt
				if auth.opt != nil {
					opts = append(opts, auth.opt)
				}
				w := app.do(t, req.method, req.path, req.body, opts...)
				m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
			})
		}
	}

	// The retired avatar upload route must not exist, even for a valid session.
	session := registerAndVerify(t, app, "retired-avatar@example.com", "Pizza1234")
	w := app.do(t, http.MethodPost, "/api/v1/users/me/avatar", map[string]any{"avatarKey": "male-default"}, withBearer(session.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	w = app.do(t, http.MethodPost, "/api/v1/users/me/avatar", nil, withBearer(session.AccessToken))
	m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
}

func TestM4AccountProfileRead(t *testing.T) {
	app := newM3App(t, nil)
	session := registerAndVerify(t, app, "profile-read@example.com", "Pizza1234")
	userID := m3UserID(t, app.pool, "profile-read@example.com")

	w := m4AccGetMe(t, app, session.AccessToken)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /users/me status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("GET /users/me Cache-Control = %q, want no-store", got)
	}
	u := m4AccDecodeUser(t, w)
	if u.ID != userID.String() {
		t.Errorf("id = %q, want %q", u.ID, userID.String())
	}
	if u.FullName != "Test Customer" {
		t.Errorf("fullName = %q, want %q", u.FullName, "Test Customer")
	}
	if u.Email != "profile-read@example.com" {
		t.Errorf("email = %q, want %q", u.Email, "profile-read@example.com")
	}
	if u.Phone != nil {
		t.Errorf("phone = %q, want null", m4AccStrVal(u.Phone))
	}
	if u.Gender != nil {
		t.Errorf("gender = %q, want null", m4AccStrVal(u.Gender))
	}
	if u.AvatarKey != "neutral-default" {
		t.Errorf("avatarKey = %q, want neutral-default", u.AvatarKey)
	}
	if u.Role != "customer" {
		t.Errorf("role = %q, want customer", u.Role)
	}
	if !u.EmailVerified {
		t.Errorf("emailVerified = false, want true")
	}
	if u.Language != "english" {
		t.Errorf("language = %q, want english", u.Language)
	}
	if !u.NotificationsEnabled {
		t.Errorf("notificationsEnabled = false, want true")
	}
	createdAt, err := time.Parse(time.RFC3339, u.CreatedAt)
	if err != nil {
		t.Errorf("createdAt %q is not RFC3339: %v", u.CreatedAt, err)
	} else if createdAt.IsZero() {
		t.Errorf("createdAt is the zero time")
	}

	row := m4AccDBUserRow(t, app, userID)
	if row.ID != userID || row.Email != "profile-read@example.com" || row.FullName != "Test Customer" {
		t.Errorf("stored identity = %+v", row)
	}
	if row.Phone != nil || row.Gender != nil {
		t.Errorf("stored phone/gender = %q/%q, want null/null", m4AccStrVal(row.Phone), m4AccStrVal(row.Gender))
	}
	if row.AvatarKey != "neutral-default" || row.Language != "english" || !row.NotificationsEnabled || row.DeletedAt != nil {
		t.Errorf("stored profile = %+v", row)
	}
}

func TestM4AccountProfileUpdate(t *testing.T) {
	app := newM3App(t, nil)
	session := registerAndVerify(t, app, "profile-update@example.com", "Pizza1234")
	userID := m3UserID(t, app.pool, "profile-update@example.com")
	token := session.AccessToken

	t.Run("partial fullName trims and persists", func(t *testing.T) {
		w := m4AccPatchMe(t, app, token, map[string]any{"fullName": "  Asha Rao  "})
		u := m4AccExpectOKUser(t, w)
		if u.FullName != "Asha Rao" {
			t.Fatalf("fullName = %q, want %q", u.FullName, "Asha Rao")
		}
		if u.ID != userID.String() || u.Email != "profile-update@example.com" ||
			u.Phone != nil || u.Gender != nil || u.AvatarKey != "neutral-default" ||
			u.Role != "customer" || !u.EmailVerified || u.Language != "english" || !u.NotificationsEnabled {
			t.Errorf("partial fullName changed other fields: %+v", u)
		}

		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.FullName != "Asha Rao" || gu.Email != "profile-update@example.com" || gu.Phone != nil || gu.Gender != nil {
			t.Errorf("persisted GET user = %+v", gu)
		}
		if row.FullName != "Asha Rao" || row.Email != "profile-update@example.com" || row.Phone != nil || row.Gender != nil || row.AvatarKey != "neutral-default" {
			t.Errorf("persisted DB row = %+v", row)
		}
	})

	t.Run("phone normalization persists and clears", func(t *testing.T) {
		for _, input := range []string{"9800098998", "+919800098998", "09800098998"} {
			w := m4AccPatchMe(t, app, token, map[string]any{"phone": input})
			u := m4AccExpectOKUser(t, w)
			if u.Phone == nil || *u.Phone != "+919800098998" {
				t.Fatalf("PATCH phone %q -> phone = %q, want +919800098998", input, m4AccStrVal(u.Phone))
			}
			if u.FullName != "Asha Rao" {
				t.Errorf("PATCH phone %q changed fullName to %q", input, u.FullName)
			}
			gu, row := m4AccFetchPersisted(t, app, userID, token)
			if gu.Phone == nil || *gu.Phone != "+919800098998" {
				t.Errorf("GET phone after %q = %q, want +919800098998", input, m4AccStrVal(gu.Phone))
			}
			if row.Phone == nil || *row.Phone != "+919800098998" {
				t.Errorf("DB phone after %q = %q, want +919800098998", input, m4AccStrVal(row.Phone))
			}
			if row.FullName != "Asha Rao" {
				t.Errorf("DB fullName after %q phone = %q, want Asha Rao", input, row.FullName)
			}
		}

		for _, bad := range []string{"12345", "5800098998"} {
			w := m4AccPatchMe(t, app, token, map[string]any{"phone": bad})
			m4AccExpectValidationField(t, w, "phone")
			gu, row := m4AccFetchPersisted(t, app, userID, token)
			if gu.Phone == nil || *gu.Phone != "+919800098998" {
				t.Errorf("invalid phone %q changed GET phone to %q", bad, m4AccStrVal(gu.Phone))
			}
			if row.Phone == nil || *row.Phone != "+919800098998" {
				t.Errorf("invalid phone %q changed DB phone to %q", bad, m4AccStrVal(row.Phone))
			}
		}

		w := m4AccPatchMe(t, app, token, map[string]any{"phone": 9800098998})
		m4AccExpectValidationField(t, w, "phone")

		w = m4AccPatchMe(t, app, token, map[string]any{"phone": nil})
		u := m4AccExpectOKUser(t, w)
		if u.Phone != nil {
			t.Errorf("explicit null phone = %q, want null", m4AccStrVal(u.Phone))
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.Phone != nil || row.Phone != nil {
			t.Errorf("explicit null phone not persisted: GET=%q DB=%q", m4AccStrVal(gu.Phone), m4AccStrVal(row.Phone))
		}

		w = m4AccPatchMe(t, app, token, map[string]any{"phone": "9800098998"})
		u = m4AccExpectOKUser(t, w)
		if u.Phone == nil || *u.Phone != "+919800098998" {
			t.Fatalf("reset phone = %q, want +919800098998", m4AccStrVal(u.Phone))
		}
		w = m4AccPatchMe(t, app, token, map[string]any{"phone": ""})
		u = m4AccExpectOKUser(t, w)
		if u.Phone != nil {
			t.Errorf("empty-string phone = %q, want null", m4AccStrVal(u.Phone))
		}
		gu, row = m4AccFetchPersisted(t, app, userID, token)
		if gu.Phone != nil || row.Phone != nil {
			t.Errorf("empty-string phone not persisted as null: GET=%q DB=%q", m4AccStrVal(gu.Phone), m4AccStrVal(row.Phone))
		}
	})

	t.Run("fullName validation", func(t *testing.T) {
		cases := []struct {
			name  string
			body  any
			issue string
		}{
			{"too short", map[string]any{"fullName": "A"}, ""},
			{"whitespace only", map[string]any{"fullName": "   "}, ""},
			{"null", map[string]any{"fullName": nil}, "must be a string"},
			{"non-string", map[string]any{"fullName": 123}, "must be a string"},
		}
		for _, tc := range cases {
			w := m4AccPatchMe(t, app, token, tc.body)
			env := m4AccExpectValidationField(t, w, "fullName")
			if tc.issue != "" {
				if got := m4AccMustDetail(t, env, "fullName").Issue; got != tc.issue {
					t.Errorf("%s: fullName issue = %q, want %q", tc.name, got, tc.issue)
				}
			}
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.FullName != "Asha Rao" || row.FullName != "Asha Rao" {
			t.Errorf("invalid fullName changed stored name: GET=%q DB=%q", gu.FullName, row.FullName)
		}
	})

	t.Run("email and unknown fields rejected", func(t *testing.T) {
		w := m4AccPatchMe(t, app, token, map[string]any{"email": "changed@example.com"})
		env := m4AccExpectValidationField(t, w, "email")
		if got := m4AccMustDetail(t, env, "email").Issue; got != "is not allowed" {
			t.Errorf("email issue = %q, want %q", got, "is not allowed")
		}

		// A valid field in the same body must not be applied when email is rejected.
		w = m4AccPatchMe(t, app, token, map[string]any{"fullName": "Changed Name", "email": "changed@example.com"})
		m4AccExpectValidationField(t, w, "email")

		w = m4AccPatchMe(t, app, token, map[string]any{"role": "admin"})
		m4AccExpectValidationField(t, w, "role")
		w = m4AccPatchMe(t, app, token, map[string]any{"isBlocked": true})
		m4AccExpectValidationField(t, w, "isBlocked")

		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.Email != "profile-update@example.com" || gu.FullName != "Asha Rao" || gu.Role != "customer" {
			t.Errorf("rejected fields mutated user: %+v", gu)
		}
		if row.Email != "profile-update@example.com" || row.FullName != "Asha Rao" {
			t.Errorf("rejected fields mutated DB row: %+v", row)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE id = $1 AND role = 'customer' AND is_blocked = false`, userID); n != 1 {
			t.Errorf("role/is_blocked changed in DB (matches = %d, want 1)", n)
		}
	})

	t.Run("empty and malformed bodies", func(t *testing.T) {
		w := m4AccPatchMe(t, app, token, map[string]any{})
		env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		if env.Error.Message != "at least one field is required" {
			t.Errorf("empty body message = %q, want %q", env.Error.Message, "at least one field is required")
		}
		for _, body := range []any{nil, `{"fullName":`, `{"fullName":"Asha Rao"}{"fullName":"Other"}`} {
			w = m4AccPatchMe(t, app, token, body)
			m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.FullName != "Asha Rao" || row.FullName != "Asha Rao" {
			t.Errorf("malformed PATCH changed fullName: GET=%q DB=%q", gu.FullName, row.FullName)
		}
	})

	t.Run("gender updates and clears without touching avatar", func(t *testing.T) {
		for _, gender := range []string{"male", "female", "other"} {
			w := m4AccPatchMe(t, app, token, map[string]any{"gender": gender})
			u := m4AccExpectOKUser(t, w)
			if u.Gender == nil || *u.Gender != gender {
				t.Fatalf("PATCH gender %q -> %q", gender, m4AccStrVal(u.Gender))
			}
			if u.AvatarKey != "neutral-default" {
				t.Errorf("PATCH gender %q changed avatarKey to %q", gender, u.AvatarKey)
			}
			gu, row := m4AccFetchPersisted(t, app, userID, token)
			if gu.Gender == nil || *gu.Gender != gender || gu.AvatarKey != "neutral-default" {
				t.Errorf("GET after gender %q: gender=%q avatarKey=%q", gender, m4AccStrVal(gu.Gender), gu.AvatarKey)
			}
			if row.Gender == nil || *row.Gender != gender || row.AvatarKey != "neutral-default" {
				t.Errorf("DB after gender %q: gender=%q avatarKey=%q", gender, m4AccStrVal(row.Gender), row.AvatarKey)
			}
		}

		w := m4AccPatchMe(t, app, token, map[string]any{"gender": "unknown"})
		m4AccExpectValidationField(t, w, "gender")
		_, row := m4AccFetchPersisted(t, app, userID, token)
		if row.Gender == nil || *row.Gender != "other" {
			t.Errorf("invalid gender changed DB gender to %q", m4AccStrVal(row.Gender))
		}

		w = m4AccPatchMe(t, app, token, map[string]any{"gender": nil})
		u := m4AccExpectOKUser(t, w)
		if u.Gender != nil {
			t.Errorf("explicit null gender = %q, want null", m4AccStrVal(u.Gender))
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.Gender != nil || row.Gender != nil {
			t.Errorf("explicit null gender not persisted: GET=%q DB=%q", m4AccStrVal(gu.Gender), m4AccStrVal(row.Gender))
		}
	})

	t.Run("explicit null fullName and avatarKey rejected", func(t *testing.T) {
		for _, field := range []string{"fullName", "avatarKey"} {
			w := m4AccPatchMe(t, app, token, map[string]any{field: nil})
			env := m4AccExpectValidationField(t, w, field)
			if got := m4AccMustDetail(t, env, field).Issue; got != "must be a string" {
				t.Errorf("%s null issue = %q, want %q", field, got, "must be a string")
			}
		}
		w := m4AccPatchMe(t, app, token, map[string]any{"avatarKey": "   "})
		m4AccExpectValidationField(t, w, "avatarKey")

		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.FullName != "Asha Rao" || gu.AvatarKey != "neutral-default" {
			t.Errorf("rejected null fields mutated GET user: fullName=%q avatarKey=%q", gu.FullName, gu.AvatarKey)
		}
		if row.FullName != "Asha Rao" || row.AvatarKey != "neutral-default" {
			t.Errorf("rejected null fields mutated DB row: fullName=%q avatarKey=%q", row.FullName, row.AvatarKey)
		}
	})
}

func TestM4AccountPreferences(t *testing.T) {
	app := newM3App(t, nil)
	session := registerAndVerify(t, app, "preferences@example.com", "Pizza1234")
	userID := m3UserID(t, app.pool, "preferences@example.com")
	token := session.AccessToken

	t.Run("notifications toggle persists and keeps language", func(t *testing.T) {
		w := m4AccPatchPrefs(t, app, token, map[string]any{"notificationsEnabled": false})
		u := m4AccExpectOKUser(t, w)
		if u.NotificationsEnabled {
			t.Fatalf("notificationsEnabled = true, want false")
		}
		if u.Language != "english" {
			t.Errorf("language = %q, want english (unchanged)", u.Language)
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.NotificationsEnabled || gu.Language != "english" {
			t.Errorf("GET after disabling notifications = %+v", gu)
		}
		if row.NotificationsEnabled || row.Language != "english" {
			t.Errorf("DB after disabling notifications = %+v", row)
		}
	})

	t.Run("language updates persist and preserve notifications", func(t *testing.T) {
		for _, lang := range []string{"hindi", "marathi", "english"} {
			w := m4AccPatchPrefs(t, app, token, map[string]any{"language": lang})
			u := m4AccExpectOKUser(t, w)
			if u.Language != lang {
				t.Fatalf("PATCH language %q -> %q", lang, u.Language)
			}
			if u.NotificationsEnabled {
				t.Errorf("PATCH language %q changed notificationsEnabled to true", lang)
			}
			gu, row := m4AccFetchPersisted(t, app, userID, token)
			if gu.Language != lang || gu.NotificationsEnabled {
				t.Errorf("GET after language %q: language=%q notificationsEnabled=%v", lang, gu.Language, gu.NotificationsEnabled)
			}
			if row.Language != lang || row.NotificationsEnabled {
				t.Errorf("DB after language %q: language=%q notificationsEnabled=%v", lang, row.Language, row.NotificationsEnabled)
			}
		}

		w := m4AccPatchPrefs(t, app, token, map[string]any{"notificationsEnabled": true})
		u := m4AccExpectOKUser(t, w)
		if !u.NotificationsEnabled || u.Language != "english" {
			t.Errorf("re-enabling notifications changed language or failed: %+v", u)
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if !gu.NotificationsEnabled || gu.Language != "english" || !row.NotificationsEnabled || row.Language != "english" {
			t.Errorf("re-enable not persisted: GET=%+v DB=%+v", gu, row)
		}
	})

	t.Run("invalid language rejected with field detail", func(t *testing.T) {
		bodies := []any{
			map[string]any{"language": "french"},
			map[string]any{"language": ""},
			map[string]any{"language": 42},
			map[string]any{"language": nil},
			map[string]any{"language": "Hindi"},
		}
		for _, body := range bodies {
			w := m4AccPatchPrefs(t, app, token, body)
			env := m4AccExpectValidationField(t, w, "language")
			if got := m4AccMustDetail(t, env, "language").Issue; got != "must be one of english, hindi, or marathi" {
				t.Errorf("language issue for body %v = %q", body, got)
			}
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.Language != "english" || gu.NotificationsEnabled != true || row.Language != "english" || row.NotificationsEnabled != true {
			t.Errorf("invalid language changed stored prefs: GET=%+v DB=%+v", gu, row)
		}
	})

	t.Run("invalid notificationsEnabled rejected", func(t *testing.T) {
		bodies := []any{
			map[string]any{"notificationsEnabled": "false"},
			map[string]any{"notificationsEnabled": "true"},
			map[string]any{"notificationsEnabled": nil},
			map[string]any{"notificationsEnabled": 0},
		}
		for _, body := range bodies {
			w := m4AccPatchPrefs(t, app, token, body)
			m4AccExpectValidationField(t, w, "notificationsEnabled")
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.NotificationsEnabled != true || row.NotificationsEnabled != true || gu.Language != "english" || row.Language != "english" {
			t.Errorf("invalid notificationsEnabled changed stored prefs: GET=%+v DB=%+v", gu, row)
		}
	})

	t.Run("unknown field, empty and malformed bodies", func(t *testing.T) {
		w := m4AccPatchPrefs(t, app, token, map[string]any{"theme": "dark"})
		m4AccExpectValidationField(t, w, "theme")

		w = m4AccPatchPrefs(t, app, token, map[string]any{"language": "hindi", "role": "admin"})
		m4AccExpectValidationField(t, w, "role")

		w = m4AccPatchPrefs(t, app, token, map[string]any{})
		env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		if env.Error.Message != "at least one field is required" {
			t.Errorf("empty body message = %q, want %q", env.Error.Message, "at least one field is required")
		}
		for _, body := range []any{nil, `{"language":`} {
			w = m4AccPatchPrefs(t, app, token, body)
			m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.Language != "english" || !gu.NotificationsEnabled || row.Language != "english" || !row.NotificationsEnabled {
			t.Errorf("rejected bodies changed stored prefs: GET=%+v DB=%+v", gu, row)
		}
	})

	t.Run("combined update and multi-field validation", func(t *testing.T) {
		w := m4AccPatchPrefs(t, app, token, map[string]any{"notificationsEnabled": false, "language": "marathi"})
		u := m4AccExpectOKUser(t, w)
		if u.NotificationsEnabled || u.Language != "marathi" {
			t.Fatalf("combined update = %+v", u)
		}
		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.NotificationsEnabled || gu.Language != "marathi" || row.NotificationsEnabled || row.Language != "marathi" {
			t.Errorf("combined update not persisted: GET=%+v DB=%+v", gu, row)
		}

		w = m4AccPatchPrefs(t, app, token, map[string]any{"notificationsEnabled": "no", "language": "french"})
		env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		m4AccMustDetail(t, env, "notificationsEnabled")
		m4AccMustDetail(t, env, "language")
		gu, row = m4AccFetchPersisted(t, app, userID, token)
		if gu.NotificationsEnabled || gu.Language != "marathi" || row.NotificationsEnabled || row.Language != "marathi" {
			t.Errorf("invalid combined update changed stored prefs: GET=%+v DB=%+v", gu, row)
		}
	})
}

func TestM4AccountAvatarPresets(t *testing.T) {
	app := newM3App(t, nil)

	t.Run("registration defaults from gender", func(t *testing.T) {
		cases := []struct {
			name       string
			email      string
			gender     *string
			avatarKey  *string
			wantGender *string
			wantAvatar string
		}{
			{"no gender or avatar", "preset-none@example.com", nil, nil, nil, "neutral-default"},
			{"male default", "preset-male@example.com", m4AccStrPtr("male"), nil, m4AccStrPtr("male"), "male-default"},
			{"female default", "preset-female@example.com", m4AccStrPtr("female"), nil, m4AccStrPtr("female"), "female-default"},
			{"other default", "preset-other@example.com", m4AccStrPtr("other"), nil, m4AccStrPtr("other"), "neutral-default"},
			{"explicit neutral beats gender", "preset-explicit-neutral@example.com", m4AccStrPtr("male"), m4AccStrPtr("neutral-default"), m4AccStrPtr("male"), "neutral-default"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				payload := m4AccBaseRegisterPayload(tc.email, "Pizza1234")
				if tc.gender != nil {
					payload["gender"] = *tc.gender
				}
				if tc.avatarKey != nil {
					payload["avatarKey"] = *tc.avatarKey
				}
				otpBefore := len(app.notifier.OTPs())
				w := m4AccRegister(t, app, payload)
				if w.Code != http.StatusCreated {
					t.Fatalf("register status = %d, want 201 (body=%q)", w.Code, w.Body.String())
				}
				reg := m4AccDecodeRegister(t, w)
				if !reg.VerificationRequired {
					t.Errorf("verificationRequired = false, want true")
				}
				if reg.User.Email != tc.email {
					t.Errorf("registered email = %q, want %q", reg.User.Email, tc.email)
				}
				if reg.User.AvatarKey != tc.wantAvatar {
					t.Errorf("registered avatarKey = %q, want %q", reg.User.AvatarKey, tc.wantAvatar)
				}
				if (tc.wantGender == nil) != (reg.User.Gender == nil) || (tc.wantGender != nil && *reg.User.Gender != *tc.wantGender) {
					t.Errorf("registered gender = %q, want %q", m4AccStrVal(reg.User.Gender), m4AccStrVal(tc.wantGender))
				}

				session := m4AccVerifyLastOTP(t, app, tc.email, otpBefore+1)
				userID := m3UserID(t, app.pool, tc.email)
				gu, row := m4AccFetchPersisted(t, app, userID, session.AccessToken)
				if gu.AvatarKey != tc.wantAvatar {
					t.Errorf("GET avatarKey = %q, want %q", gu.AvatarKey, tc.wantAvatar)
				}
				if (tc.wantGender == nil) != (gu.Gender == nil) || (tc.wantGender != nil && *gu.Gender != *tc.wantGender) {
					t.Errorf("GET gender = %q, want %q", m4AccStrVal(gu.Gender), m4AccStrVal(tc.wantGender))
				}
				if row.AvatarKey != tc.wantAvatar {
					t.Errorf("DB avatar_key = %q, want %q", row.AvatarKey, tc.wantAvatar)
				}
				if (tc.wantGender == nil) != (row.Gender == nil) || (tc.wantGender != nil && *row.Gender != *tc.wantGender) {
					t.Errorf("DB gender = %q, want %q", m4AccStrVal(row.Gender), m4AccStrVal(tc.wantGender))
				}
			})
		}
	})

	t.Run("registration rejects unknown avatarKey", func(t *testing.T) {
		beforeUsers := tableCount(t, app.pool, "users")
		beforeOTPs := len(app.notifier.OTPs())
		payload := m4AccBaseRegisterPayload("preset-unknown@example.com", "Pizza1234")
		payload["avatarKey"] = "not-a-preset"
		w := m4AccRegister(t, app, payload)
		env := m4AccExpectValidationField(t, w, "avatarKey")
		if got := m4AccMustDetail(t, env, "avatarKey").Issue; got != "is not an allowed avatar key" {
			t.Errorf("avatarKey issue = %q, want %q", got, "is not an allowed avatar key")
		}
		if after := tableCount(t, app.pool, "users"); after != beforeUsers {
			t.Errorf("users count after rejected registration = %d, want %d", after, beforeUsers)
		}
		if after := len(app.notifier.OTPs()); after != beforeOTPs {
			t.Errorf("notifier OTP count after rejected registration = %d, want %d", after, beforeOTPs)
		}
	})

	t.Run("D37 gender changes never replace avatar", func(t *testing.T) {
		payload := m4AccBaseRegisterPayload("d37@example.com", "Pizza1234")
		payload["gender"] = "male"
		d37OTPs := len(app.notifier.OTPs())
		w := m4AccRegister(t, app, payload)
		if w.Code != http.StatusCreated {
			t.Fatalf("register status = %d, want 201 (body=%q)", w.Code, w.Body.String())
		}
		session := m4AccVerifyLastOTP(t, app, "d37@example.com", d37OTPs+1)
		userID := m3UserID(t, app.pool, "d37@example.com")
		token := session.AccessToken

		gu, row := m4AccFetchPersisted(t, app, userID, token)
		if gu.AvatarKey != "male-default" || gu.Gender == nil || *gu.Gender != "male" || row.AvatarKey != "male-default" {
			t.Fatalf("initial registered profile: GET=%+v DB=%+v", gu, row)
		}

		// Changing gender on an initial default avatar keeps that default.
		w = m4AccPatchMe(t, app, token, map[string]any{"gender": "female"})
		u := m4AccExpectOKUser(t, w)
		if u.Gender == nil || *u.Gender != "female" {
			t.Fatalf("PATCH gender female -> %q", m4AccStrVal(u.Gender))
		}
		if u.AvatarKey != "male-default" {
			t.Errorf("PATCH gender female changed avatarKey to %q, want male-default", u.AvatarKey)
		}
		gu, row = m4AccFetchPersisted(t, app, userID, token)
		if gu.AvatarKey != "male-default" || row.AvatarKey != "male-default" || row.Gender == nil || *row.Gender != "female" {
			t.Errorf("after gender female: GET avatar=%q DB avatar=%q gender=%q", gu.AvatarKey, row.AvatarKey, m4AccStrVal(row.Gender))
		}

		// PATCH avatarKey to another allowed preset.
		w = m4AccPatchMe(t, app, token, map[string]any{"avatarKey": "female-default"})
		u = m4AccExpectOKUser(t, w)
		if u.AvatarKey != "female-default" || u.Gender == nil || *u.Gender != "female" {
			t.Errorf("PATCH avatarKey female-default -> avatar=%q gender=%q", u.AvatarKey, m4AccStrVal(u.Gender))
		}
		gu, row = m4AccFetchPersisted(t, app, userID, token)
		if gu.AvatarKey != "female-default" || row.AvatarKey != "female-default" {
			t.Errorf("avatar update not persisted: GET=%q DB=%q", gu.AvatarKey, row.AvatarKey)
		}

		// Changing gender later does not replace the chosen avatar.
		w = m4AccPatchMe(t, app, token, map[string]any{"gender": "male"})
		u = m4AccExpectOKUser(t, w)
		if u.Gender == nil || *u.Gender != "male" || u.AvatarKey != "female-default" {
			t.Errorf("PATCH gender male after avatar: gender=%q avatar=%q", m4AccStrVal(u.Gender), u.AvatarKey)
		}
		gu, row = m4AccFetchPersisted(t, app, userID, token)
		if gu.AvatarKey != "female-default" || row.AvatarKey != "female-default" || row.Gender == nil || *row.Gender != "male" {
			t.Errorf("after gender male: GET avatar=%q DB avatar=%q gender=%q", gu.AvatarKey, row.AvatarKey, m4AccStrVal(row.Gender))
		}

		// Explicit neutral-default is also preserved across a later gender change.
		w = m4AccPatchMe(t, app, token, map[string]any{"avatarKey": "neutral-default"})
		u = m4AccExpectOKUser(t, w)
		if u.AvatarKey != "neutral-default" {
			t.Fatalf("PATCH avatarKey neutral-default -> %q", u.AvatarKey)
		}
		w = m4AccPatchMe(t, app, token, map[string]any{"gender": "female"})
		u = m4AccExpectOKUser(t, w)
		if u.Gender == nil || *u.Gender != "female" || u.AvatarKey != "neutral-default" {
			t.Errorf("PATCH gender female after neutral avatar: gender=%q avatar=%q", m4AccStrVal(u.Gender), u.AvatarKey)
		}

		// Unknown or empty avatar keys are rejected and leave the stored key intact.
		for _, body := range []any{
			map[string]any{"avatarKey": "unknown-key"},
			map[string]any{"avatarKey": "  "},
			map[string]any{"gender": "male", "avatarKey": "bogus-key"},
		} {
			w = m4AccPatchMe(t, app, token, body)
			m4AccExpectValidationField(t, w, "avatarKey")
		}
		gu, row = m4AccFetchPersisted(t, app, userID, token)
		if gu.AvatarKey != "neutral-default" || row.AvatarKey != "neutral-default" || row.Gender == nil || *row.Gender != "female" {
			t.Errorf("invalid avatar patches changed stored values: GET=%+v DB=%+v", gu, row)
		}
	})

	t.Run("custom AVATAR_KEYS allowlist", func(t *testing.T) {
		customApp := newM3App(t, func(cfg *config.Config) {
			cfg.AvatarKeys = []string{"neutral-default", "custom-key"}
		})

		payload := m4AccBaseRegisterPayload("custom-avatar@example.com", "Pizza1234")
		payload["avatarKey"] = "custom-key"
		w := m4AccRegister(t, customApp, payload)
		if w.Code != http.StatusCreated {
			t.Fatalf("register custom avatar status = %d, want 201 (body=%q)", w.Code, w.Body.String())
		}
		reg := m4AccDecodeRegister(t, w)
		if reg.User.AvatarKey != "custom-key" {
			t.Errorf("registered avatarKey = %q, want custom-key", reg.User.AvatarKey)
		}
		session := m4AccVerifyLastOTP(t, customApp, "custom-avatar@example.com", 1)
		userID := m3UserID(t, customApp.pool, "custom-avatar@example.com")

		w = m4AccPatchMe(t, customApp, session.AccessToken, map[string]any{"avatarKey": "neutral-default"})
		u := m4AccExpectOKUser(t, w)
		if u.AvatarKey != "neutral-default" {
			t.Fatalf("PATCH avatarKey neutral-default -> %q", u.AvatarKey)
		}
		w = m4AccPatchMe(t, customApp, session.AccessToken, map[string]any{"avatarKey": "custom-key"})
		u = m4AccExpectOKUser(t, w)
		if u.AvatarKey != "custom-key" {
			t.Fatalf("PATCH avatarKey custom-key -> %q", u.AvatarKey)
		}
		gu, row := m4AccFetchPersisted(t, customApp, userID, session.AccessToken)
		if gu.AvatarKey != "custom-key" || row.AvatarKey != "custom-key" {
			t.Errorf("custom avatar not persisted: GET=%q DB=%q", gu.AvatarKey, row.AvatarKey)
		}

		w = m4AccPatchMe(t, customApp, session.AccessToken, map[string]any{"avatarKey": "male-default"})
		m4AccExpectValidationField(t, w, "avatarKey")
		gu, row = m4AccFetchPersisted(t, customApp, userID, session.AccessToken)
		if gu.AvatarKey != "custom-key" || row.AvatarKey != "custom-key" {
			t.Errorf("rejected male-default changed avatar: GET=%q DB=%q", gu.AvatarKey, row.AvatarKey)
		}

		beforeUsers := tableCount(t, customApp.pool, "users")
		rejected := m4AccBaseRegisterPayload("custom-avatar-rejected@example.com", "Pizza1234")
		rejected["avatarKey"] = "male-default"
		w = m4AccRegister(t, customApp, rejected)
		m4AccExpectValidationField(t, w, "avatarKey")
		if after := tableCount(t, customApp.pool, "users"); after != beforeUsers {
			t.Errorf("users count after rejected custom-config registration = %d, want %d", after, beforeUsers)
		}
	})
}

func TestM4AccountDeleteValidation(t *testing.T) {
	app := newM3App(t, nil)
	const (
		email    = "delete-validation@example.com"
		password = "Pizza1234"
	)
	session := registerAndVerify(t, app, email, password)
	userID := m3UserID(t, app.pool, email)
	token := session.AccessToken

	w := app.do(t, http.MethodDelete, "/api/v1/users/me", map[string]any{"password": password})
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)

	w = app.do(t, http.MethodDelete, "/api/v1/users/me", nil, withBearer(token))
	m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)

	cases := []struct {
		name  string
		body  any
		field string
		issue string
	}{
		{"missing password", map[string]any{}, "password", "is required"},
		{"null password", map[string]any{"password": nil}, "password", "is required"},
		{"empty password", map[string]any{"password": ""}, "password", "is required"},
		{"numeric password", map[string]any{"password": 123}, "password", "must be a string"},
		{"boolean password", map[string]any{"password": true}, "password", "must be a string"},
		{"unknown field", map[string]any{"password": password, "reason": "bye"}, "reason", "is not allowed"},
		{"malformed JSON", `{"password":`, "", ""},
		{"trailing JSON", `{"password":"Pizza1234"}{"password":"Pizza1234"}`, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := app.do(t, http.MethodDelete, "/api/v1/users/me", tc.body, withBearer(token))
			env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
			if tc.field != "" {
				d := m4AccMustDetail(t, env, tc.field)
				if tc.issue != "" && d.Issue != tc.issue {
					t.Errorf("detail issue = %q, want %q", d.Issue, tc.issue)
				}
			}
			row := m4AccDBUserRow(t, app, userID)
			if row.DeletedAt != nil {
				t.Errorf("invalid DELETE marked account deleted")
			}
			if row.Email != email {
				t.Errorf("invalid DELETE changed email to %q", row.Email)
			}
			if row.FullName != "Test Customer" {
				t.Errorf("invalid DELETE changed fullName to %q", row.FullName)
			}
		})
	}

	t.Run("wrong password rejected without revocation", func(t *testing.T) {
		w := app.do(t, http.MethodDelete, "/api/v1/users/me", map[string]any{"password": "WrongPass1"}, withBearer(token))
		env := m4AccExpectValidationField(t, w, "password")
		if env.Error.Message != "password is incorrect" {
			t.Errorf("wrong-password message = %q, want %q", env.Error.Message, "password is incorrect")
		}
		if got := m4AccMustDetail(t, env, "password").Issue; got != "is incorrect" {
			t.Errorf("wrong-password issue = %q, want %q", got, "is incorrect")
		}
		row := m4AccDBUserRow(t, app, userID)
		if row.DeletedAt != nil || row.Email != email || row.FullName != "Test Customer" {
			t.Errorf("wrong password mutated user: %+v", row)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, userID); n != 1 {
			t.Errorf("active refresh tokens after failed delete = %d, want 1", n)
		}
		if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NOT NULL`, userID); n != 0 {
			t.Errorf("revoked refresh tokens after failed delete = %d, want 0", n)
		}

		// The account and existing session remain usable.
		gw := m4AccGetMe(t, app, token)
		if gw.Code != http.StatusOK {
			t.Errorf("GET /users/me after failed delete status = %d, want 200", gw.Code)
		}
		lw := m3Login(t, app, email, password)
		if lw.Code != http.StatusOK {
			t.Fatalf("login after failed delete status = %d, want 200 (body=%q)", lw.Code, lw.Body.String())
		}
	})
}

func TestM4AccountDeleteFlow(t *testing.T) {
	app := newM3App(t, nil)
	const (
		email       = "delete-flow@example.com"
		password    = "Pizza1234"
		newPassword = "NewPizza99"
	)
	session1 := registerAndVerify(t, app, email, password)
	userID := m3UserID(t, app.pool, email)

	// A second login creates a second session family.
	wLogin := m3Login(t, app, email, password)
	if wLogin.Code != http.StatusOK {
		t.Fatalf("second login status = %d, want 200 (body=%q)", wLogin.Code, wLogin.Body.String())
	}
	var session2 m3AuthData
	m3DecodeData(t, wLogin, &session2)
	session2.RefreshToken = refreshCookie(t, wLogin).Value
	if session1.AccessToken == "" || session2.AccessToken == "" {
		t.Fatalf("missing access token from initial sessions")
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, userID); n != 2 {
		t.Fatalf("active refresh tokens before delete = %d, want 2", n)
	}

	// Set non-default profile fields so anonymization is observable.
	wPatch := m4AccPatchMe(t, app, session1.AccessToken, map[string]any{
		"fullName":  "Asha Rao",
		"phone":     "9800098998",
		"gender":    "female",
		"avatarKey": "female-default",
	})
	u := m4AccExpectOKUser(t, wPatch)
	if u.FullName != "Asha Rao" || u.Phone == nil || *u.Phone != "+919800098998" ||
		u.Gender == nil || *u.Gender != "female" || u.AvatarKey != "female-default" {
		t.Fatalf("profile setup before delete failed: %+v", u)
	}
	preDelete := m4AccDBUserRow(t, app, userID)
	if preDelete.DeletedAt != nil || preDelete.Email != email || preDelete.FullName != "Asha Rao" ||
		preDelete.Phone == nil || *preDelete.Phone != "+919800098998" ||
		preDelete.Gender == nil || *preDelete.Gender != "female" || preDelete.AvatarKey != "female-default" {
		t.Fatalf("DB setup before delete = %+v", preDelete)
	}

	// Create an address and an order row; deletion must not fail on them and
	// financial order records must be retained.
	wAddr := app.do(t, http.MethodPost, "/api/v1/addresses", map[string]any{
		"recipientName": "Asha Rao",
		"phone":         "9800098998",
		"line1":         "1 Karol Bagh",
		"city":          "New Delhi",
		"state":         "Delhi",
		"postalCode":    "110005",
	}, withBearer(session1.AccessToken))
	if wAddr.Code != http.StatusCreated {
		t.Fatalf("create address status = %d, want 201 (body=%q)", wAddr.Code, wAddr.Body.String())
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM addresses WHERE user_id = $1`, userID); n != 1 {
		t.Fatalf("address count before delete = %d, want 1", n)
	}
	orderID := newUUID(t)
	mustExec(t, app.pool, `
		INSERT INTO orders (
			id, order_number, user_id, status, payment_status, address_snapshot,
			subtotal_paise, delivery_fee_paise, total_paise
		) VALUES ($1, $2, $3, 'delivered', 'paid', $4::jsonb, 10000, 0, 10000)`,
		orderID, newOrderNumber(t), userID,
		`{"recipientName":"Asha Rao","line1":"1 Karol Bagh","city":"New Delhi","state":"Delhi","postalCode":"110005"}`)

	wDel := app.do(t, http.MethodDelete, "/api/v1/users/me", map[string]any{"password": password}, withBearer(session1.AccessToken))
	if wDel.Code != http.StatusNoContent {
		t.Fatalf("DELETE /users/me status = %d, want 204 (body=%q)", wDel.Code, wDel.Body.String())
	}
	if wDel.Body.Len() != 0 {
		t.Errorf("DELETE /users/me body = %q, want empty", wDel.Body.String())
	}

	deletedEmailRE := regexp.MustCompile(`^deleted\+[0-9a-f-]{36}@invalid\.local$`)
	row := m4AccDBUserRow(t, app, userID)
	if row.DeletedAt == nil {
		t.Errorf("deleted_at = NULL, want non-NULL")
	}
	if !deletedEmailRE.MatchString(row.Email) {
		t.Errorf("anonymized email = %q, want match %s", row.Email, deletedEmailRE.String())
	}
	if row.Email == email {
		t.Errorf("email was not anonymized")
	}
	if row.FullName != "Deleted user" {
		t.Errorf("full_name = %q, want %q", row.FullName, "Deleted user")
	}
	if row.Phone != nil {
		t.Errorf("phone = %q, want NULL", m4AccStrVal(row.Phone))
	}
	if row.Gender != nil {
		t.Errorf("gender = %q, want NULL", m4AccStrVal(row.Gender))
	}
	if row.AvatarKey != "neutral-default" {
		t.Errorf("avatar_key = %q, want neutral-default", row.AvatarKey)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE email = $1`, email); n != 0 {
		t.Errorf("users with original email after delete = %d, want 0", n)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM orders WHERE id = $1 AND user_id = $2`, orderID, userID); n != 1 {
		t.Errorf("order row retained count = %d, want 1", n)
	}
	if status := queryString(t, app.pool, `SELECT status FROM orders WHERE id = $1`, orderID); status != "delivered" {
		t.Errorf("retained order status = %q, want delivered", status)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, userID); n != 0 {
		t.Errorf("active refresh tokens after delete = %d, want 0", n)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NOT NULL`, userID); n < 2 {
		t.Errorf("revoked refresh tokens after delete = %d, want at least 2", n)
	}

	// Both access tokens and both refresh tokens must be dead.
	for _, tc := range []struct {
		name  string
		token string
	}{
		{"first session", session1.AccessToken},
		{"second session", session2.AccessToken},
	} {
		t.Run("old access token/"+tc.name, func(t *testing.T) {
			w := app.do(t, http.MethodGet, "/api/v1/auth/me", nil, withBearer(tc.token))
			m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
			w = m4AccGetMe(t, app, tc.token)
			m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
		})
	}
	wRefresh := app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(session1.RefreshToken))
	m3ExpectError(t, wRefresh, http.StatusUnauthorized, response.CodeTokenReused)
	if hasRefreshCookie(wRefresh) {
		t.Errorf("failed refresh after deletion set a refresh cookie")
	}
	wRefresh = app.do(t, http.MethodPost, "/api/v1/auth/refresh", map[string]any{"refreshToken": session2.RefreshToken}, withHeader("X-Client-Type", "native"))
	m3ExpectError(t, wRefresh, http.StatusUnauthorized, response.CodeTokenReused)

	m3FlushRateLimits(t, app)
	wOldLogin := m3Login(t, app, email, password)
	m3ExpectError(t, wOldLogin, http.StatusUnauthorized, response.CodeUnauthenticated)
	if hasRefreshCookie(wOldLogin) {
		t.Errorf("deleted user login set a refresh cookie")
	}

	// The original email is immediately reusable.
	m3FlushRateLimits(t, app)
	reRegOTPs := len(app.notifier.OTPs())
	wReg := m3Register(t, app, email, newPassword)
	if wReg.Code != http.StatusCreated {
		t.Fatalf("re-register after delete status = %d, want 201 (body=%q)", wReg.Code, wReg.Body.String())
	}
	regData := m4AccDecodeRegister(t, wReg)
	newUserID, err := uuid.Parse(regData.User.ID)
	if err != nil {
		t.Fatalf("parse re-registered user id %q: %v", regData.User.ID, err)
	}
	if newUserID == userID {
		t.Fatalf("re-registered user id = %s, want a new id distinct from %s", newUserID, userID)
	}
	if regData.User.Email != email {
		t.Errorf("re-registered email = %q, want %q", regData.User.Email, email)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE email = $1`, email); n != 1 {
		t.Errorf("users with original email after re-register = %d, want 1", n)
	}
	oldRowAfterReregister := m4AccDBUserRow(t, app, userID)
	if oldRowAfterReregister.DeletedAt == nil || oldRowAfterReregister.Email != row.Email || oldRowAfterReregister.FullName != "Deleted user" {
		t.Errorf("old deleted row changed after re-register: %+v", oldRowAfterReregister)
	}
	newRowBeforeVerify := m4AccDBUserRow(t, app, newUserID)
	if newRowBeforeVerify.DeletedAt != nil || newRowBeforeVerify.Email != email || newRowBeforeVerify.FullName != "Test Customer" {
		t.Errorf("new user row after re-register = %+v", newRowBeforeVerify)
	}

	// Old tokens stay dead and cannot delete the new account.
	for _, tc := range []struct {
		name  string
		token string
	}{
		{"first session", session1.AccessToken},
		{"second session", session2.AccessToken},
	} {
		w := app.do(t, http.MethodDelete, "/api/v1/users/me", map[string]any{"password": password}, withBearer(tc.token))
		m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
		w = app.do(t, http.MethodDelete, "/api/v1/users/me", map[string]any{"password": newPassword}, withBearer(tc.token))
		m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE id = $1 AND deleted_at IS NULL`, newUserID); n != 1 {
		t.Errorf("old-token DELETE affected new user (active matches = %d)", n)
	}

	// Verify the new account and exercise deletion with its own session.
	m3FlushRateLimits(t, app)
	newSession := m4AccVerifyLastOTP(t, app, email, reRegOTPs+1)

	wWrong := app.do(t, http.MethodDelete, "/api/v1/users/me", map[string]any{"password": password}, withBearer(newSession.AccessToken))
	env := m4AccExpectValidationField(t, wWrong, "password")
	if got := m4AccMustDetail(t, env, "password").Issue; got != "is incorrect" {
		t.Errorf("new user wrong-password delete issue = %q, want %q", got, "is incorrect")
	}
	if n := queryInt(t, app.pool, `SELECT count(*) FROM users WHERE id = $1 AND deleted_at IS NULL`, newUserID); n != 1 {
		t.Errorf("new user should remain active after wrong-password delete")
	}

	wDelNew := app.do(t, http.MethodDelete, "/api/v1/users/me", map[string]any{"password": newPassword}, withBearer(newSession.AccessToken))
	if wDelNew.Code != http.StatusNoContent {
		t.Fatalf("new user DELETE status = %d, want 204 (body=%q)", wDelNew.Code, wDelNew.Body.String())
	}
	if wDelNew.Body.Len() != 0 {
		t.Errorf("new user DELETE body = %q, want empty", wDelNew.Body.String())
	}
	newRowAfterDelete := m4AccDBUserRow(t, app, newUserID)
	if newRowAfterDelete.DeletedAt == nil {
		t.Errorf("new user deleted_at = NULL, want non-NULL")
	}
	if !deletedEmailRE.MatchString(newRowAfterDelete.Email) || newRowAfterDelete.Email == email {
		t.Errorf("new user anonymized email = %q, want anonymized pattern", newRowAfterDelete.Email)
	}
	if newRowAfterDelete.Email == oldRowAfterReregister.Email {
		t.Errorf("new deleted row reused old anonymized email %q", newRowAfterDelete.Email)
	}
	if newRowAfterDelete.FullName != "Deleted user" {
		t.Errorf("new user full_name = %q, want Deleted user", newRowAfterDelete.FullName)
	}
	oldRowFinal := m4AccDBUserRow(t, app, userID)
	if oldRowFinal.DeletedAt == nil || oldRowFinal.Email != oldRowAfterReregister.Email || oldRowFinal.FullName != "Deleted user" {
		t.Errorf("old deleted row changed after second deletion: %+v", oldRowFinal)
	}

	w := m4AccGetMe(t, app, newSession.AccessToken)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
	w = app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(newSession.RefreshToken))
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
}
