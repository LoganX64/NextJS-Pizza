package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	m9ContactPath      = "/api/v1/contact"
	m9AdminContactPath = "/api/v1/admin/contact-messages"
)

type m9ContactMessage struct {
	ID        string  `json:"id"`
	UserID    *string `json:"userId"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	Subject   string  `json:"subject"`
	Message   string  `json:"message"`
	Status    string  `json:"status"`
	AdminNote *string `json:"adminNote"`
	RepliedAt *string `json:"repliedAt"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
}

var (
	m9ContactMessageKeys = []string{
		"id", "userId", "name", "email", "subject", "message", "status",
		"adminNote", "repliedAt", "createdAt", "updatedAt",
	}
	m9ContactCreateKeys = []string{"id", "status"}
)

func m9ContactBody() map[string]any {
	return map[string]any{
		"name":    "Ada Lovelace",
		"email":   "ada@example.com",
		"subject": "Order support",
		"message": "My pizza arrived cold.",
	}
}

func m9SubmitContact(t *testing.T, app *m3App, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPost, m9ContactPath, body, opts...)
}

func m9DecodeContactCreateOK(t *testing.T, label string, w *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	if w.Code != http.StatusCreated {
		t.Fatalf("%s: status = %d, want 201 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	obj := m5JSONObject(t, label+" data", env.Data)
	m5AssertExactKeys(t, label+" data", obj, m9ContactCreateKeys...)
	var out struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(env.Data, &out); err != nil {
		t.Fatalf("%s: decode data: %v", label, err)
	}
	if _, err := uuid.Parse(out.ID); err != nil {
		t.Errorf("%s: id %q is not a UUID: %v", label, out.ID, err)
	}
	if out.Status != "new" {
		t.Errorf("%s: status = %q, want new", label, out.Status)
	}
	return out.ID, out.Status
}

type m9ContactRow struct {
	Name            string
	Email           string
	Subject         string
	Message         string
	Status          string
	AdminNote       *string
	UserID          *uuid.UUID
	RepliedByUserID *uuid.UUID
	RepliedAt       *time.Time
	IP              *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func m9ContactByID(t *testing.T, app *m3App, id uuid.UUID) m9ContactRow {
	t.Helper()
	var (
		row       m9ContactRow
		adminNote pgtype.Text
		userID    uuid.NullUUID
		repliedBy uuid.NullUUID
		repliedAt pgtype.Timestamptz
		ip        pgtype.Text
	)
	err := app.pool.QueryRow(context.Background(), `
		SELECT name, email::text, subject, message, status, admin_note, user_id,
		       replied_by_user_id, replied_at, host(ip), created_at, updated_at
		FROM contact_messages
		WHERE id = $1`, id).Scan(
		&row.Name, &row.Email, &row.Subject, &row.Message, &row.Status,
		&adminNote, &userID, &repliedBy, &repliedAt, &ip, &row.CreatedAt, &row.UpdatedAt,
	)
	if err != nil {
		t.Fatalf("lookup contact message %s: %v", id, err)
	}
	if adminNote.Valid {
		v := adminNote.String
		row.AdminNote = &v
	}
	if userID.Valid {
		v := userID.UUID
		row.UserID = &v
	}
	if repliedBy.Valid {
		v := repliedBy.UUID
		row.RepliedByUserID = &v
	}
	if repliedAt.Valid {
		v := repliedAt.Time.UTC()
		row.RepliedAt = &v
	}
	if ip.Valid {
		v := ip.String
		row.IP = &v
	}
	return row
}

type m9ContactFixture struct {
	ID              uuid.UUID
	UserID          *uuid.UUID
	Name            string
	Email           string
	Subject         string
	Message         string
	Status          string
	AdminNote       *string
	RepliedByUserID *uuid.UUID
	RepliedAt       *time.Time
	IP              *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func m9InsertContactMessage(t *testing.T, app *m3App, fx m9ContactFixture) uuid.UUID {
	t.Helper()
	if fx.ID == uuid.Nil {
		fx.ID = newUUID(t)
	}
	if fx.Status == "" {
		fx.Status = "new"
	}
	if fx.Name == "" {
		fx.Name = "Fixture User"
	}
	if fx.Email == "" {
		fx.Email = "fixture@example.com"
	}
	if fx.Subject == "" {
		fx.Subject = "General enquiry"
	}
	if fx.Message == "" {
		fx.Message = "Fixture message"
	}
	if fx.CreatedAt.IsZero() {
		fx.CreatedAt = time.Now().UTC()
	}
	if fx.UpdatedAt.IsZero() {
		fx.UpdatedAt = fx.CreatedAt
	}
	var (
		userID    uuid.NullUUID
		repliedBy uuid.NullUUID
		repliedAt pgtype.Timestamptz
	)
	if fx.UserID != nil {
		userID = uuid.NullUUID{UUID: *fx.UserID, Valid: true}
	}
	if fx.RepliedByUserID != nil {
		repliedBy = uuid.NullUUID{UUID: *fx.RepliedByUserID, Valid: true}
	}
	if fx.RepliedAt != nil {
		repliedAt = pgtype.Timestamptz{Time: fx.RepliedAt.UTC(), Valid: true}
	}
	m7Exec(t, app, `
		INSERT INTO contact_messages (
			id, user_id, name, email, subject, message, status, admin_note,
			replied_by_user_id, replied_at, ip, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11::text::inet, $12, $13)`,
		fx.ID, userID, fx.Name, fx.Email, fx.Subject, fx.Message, fx.Status,
		nullTextValue(fx.AdminNote), repliedBy, repliedAt, nullTextValue(fx.IP),
		fx.CreatedAt.UTC(), fx.UpdatedAt.UTC(),
	)
	return fx.ID
}

func m9WaitLogs(t *testing.T, app *m3App, substrings ...string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		out := app.logs.String()
		all := true
		for _, sub := range substrings {
			if !strings.Contains(out, sub) {
				all = false
				break
			}
		}
		if all {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for log substrings %q; logs=%s", substrings, out)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestM9ContactSubmitStoresMessageAndAck(t *testing.T) {
	app := newM3App(t, nil)
	body := map[string]any{
		"name":    "  Ada Lovelace  ",
		"email":   "  Ada@Example.COM  ",
		"subject": "  order SUPPORT  ",
		"message": "  My pizza arrived cold.  ",
	}
	before := time.Now().UTC()
	w := m9SubmitContact(t, app, body, withRemoteIP("203.0.113.25"))
	after := time.Now().UTC()
	idStr, _ := m9DecodeContactCreateOK(t, "POST /api/v1/contact", w)
	id := m8ParseUUID(t, "contact id", idStr)

	row := m9ContactByID(t, app, id)
	m6AssertString(t, "stored name", row.Name, "Ada Lovelace")
	m6AssertString(t, "stored email", row.Email, "ada@example.com")
	m6AssertString(t, "stored subject", row.Subject, "Order support")
	m6AssertString(t, "stored message", row.Message, "My pizza arrived cold.")
	m6AssertString(t, "stored status", row.Status, "new")
	m6AssertStringPtr(t, "stored adminNote", row.AdminNote, nil)
	if row.UserID != nil {
		t.Errorf("stored userID = %s, want NULL for public submission", *row.UserID)
	}
	if row.RepliedByUserID != nil {
		t.Errorf("stored repliedByUserID = %s, want NULL", *row.RepliedByUserID)
	}
	if row.RepliedAt != nil {
		t.Errorf("stored repliedAt = %s, want NULL", *row.RepliedAt)
	}
	m6AssertStringPtr(t, "stored ip", row.IP, m6StringPtr("203.0.113.25"))
	m3TimeWithin(t, row.CreatedAt, before, after.Sub(before)+time.Second, "created_at")
	m3TimeWithin(t, row.UpdatedAt, before, after.Sub(before)+time.Second, "updated_at")

	msgs := app.notifier.WaitTemplate(t, notify.TemplateContactAck, 1)
	msg := msgs[0]
	m6AssertString(t, "ack template", msg.Template, notify.TemplateContactAck)
	m6AssertString(t, "ack to", msg.To, "ada@example.com")
	m6AssertString(t, "ack name", msg.FullName, "Ada Lovelace")
	m6AssertString(t, "ack subject", msg.Contact.Subject, "Order support")
	m6AssertString(t, "ack message", msg.Contact.Message, "My pizza arrived cold.")
	m6AssertString(t, "ack reply", msg.Contact.Reply, "")
}

func TestM9ContactSubjectWhitelistCanonicalization(t *testing.T) {
	app := newM3App(t, nil)
	cases := []struct{ raw, canonical string }{
		{"general ENQUIRY", "General enquiry"},
		{"order support", "Order support"},
		{"CATERING & EVENTS", "Catering & events"},
		{"feedback", "Feedback"},
		{"Partnership", "Partnership"},
	}
	for i, tc := range cases {
		body := m9ContactBody()
		body["subject"] = tc.raw
		w := m9SubmitContact(t, app, body, withRemoteIP("203.0.113."+strconv.Itoa(31+i)))
		idStr, _ := m9DecodeContactCreateOK(t, "subject "+tc.raw, w)
		row := m9ContactByID(t, app, m8ParseUUID(t, "contact id", idStr))
		m6AssertString(t, "stored subject for "+tc.raw, row.Subject, tc.canonical)
	}
	app.notifier.WaitTemplate(t, notify.TemplateContactAck, len(cases))
}

func TestM9ContactValidation(t *testing.T) {
	app := newM3App(t, func(cfg *config.Config) {
		cfg.RateLimitContactRPM = 1000
	})

	// Missing and blank fields aggregate in name, email, subject, message order.
	w := m9SubmitContact(t, app, map[string]any{
		"name":    "   ",
		"email":   "",
		"subject": "",
		"message": "",
	})
	m7ExpectValidationError(t, "missing fields", w,
		"name|is required",
		"email|is required",
		"subject|is required",
		"message|is required",
	)

	w = m9SubmitContact(t, app, map[string]any{
		"name":    "Ada",
		"email":   "not-an-email",
		"subject": "Feedback",
		"message": "Hello",
	})
	m7ExpectValidationError(t, "invalid email", w, "email|must be a valid email address")

	w = m9SubmitContact(t, app, map[string]any{
		"name":    strings.Repeat("n", 121),
		"email":   "ada@example.com",
		"subject": "Feedback",
		"message": "Hello",
	})
	m7ExpectValidationError(t, "name too long", w, "name|must be at most 120 characters")

	w = m9SubmitContact(t, app, map[string]any{
		"name":    "Ada",
		"email":   "ada@example.com",
		"subject": "Feedback",
		"message": strings.Repeat("m", 5001),
	})
	m7ExpectValidationError(t, "message too long", w, "message|must be at most 5000 characters")

	w = m9SubmitContact(t, app, map[string]any{
		"name":    "Ada",
		"email":   "ada@example.com",
		"subject": "Sales pitch",
		"message": "Hello",
	})
	m7ExpectValidationError(t, "unknown subject", w,
		"subject|must be one of General enquiry, Order support, Catering & events, Feedback, Partnership",
	)

	w = m9SubmitContact(t, app, map[string]any{
		"name":    strings.Repeat("n", 121),
		"email":   "not-an-email",
		"subject": "Sales pitch",
		"message": strings.Repeat("m", 5001),
	})
	m7ExpectValidationError(t, "aggregated validation", w,
		"name|must be at most 120 characters",
		"email|must be a valid email address",
		"subject|must be one of General enquiry, Order support, Catering & events, Feedback, Partnership",
		"message|must be at most 5000 characters",
	)

	// Strict JSON body decoding rejects empty, malformed, non-object, unknown
	// and trailing payloads without details.
	valid := `{"name":"Ada","email":"ada@example.com","subject":"Feedback","message":"Hello"}`
	for _, tc := range []struct {
		label string
		body  any
	}{
		{"nil body", nil},
		{"empty body", ""},
		{"malformed json", "{"},
		{"array body", "[]"},
		{"null body", "null"},
		{"string body", `"hello"`},
		{"number body", "123"},
		{"unknown field", `{"name":"Ada","email":"ada@example.com","subject":"Feedback","message":"Hello","extra":1}`},
		{"trailing tokens", valid + ` {"extra":1}`},
		{"wrong type", `{"name":123,"email":"ada@example.com","subject":"Feedback","message":"Hello"}`},
	} {
		w = m9SubmitContact(t, app, tc.body)
		m7ExpectInvalidBody(t, "contact invalid body "+tc.label, w)
	}

	if got := tableCount(t, app.pool, "contact_messages"); got != 0 {
		t.Errorf("contact rows after validation errors = %d, want 0", got)
	}
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.Messages()); got != 0 {
		t.Errorf("emails after validation errors = %d, want 0", got)
	}

	// Rune-count boundaries are accepted and stored trimmed.
	maxName := strings.Repeat("é", 120)
	maxMessage := strings.Repeat("é", 5000)
	w = m9SubmitContact(t, app, map[string]any{
		"name":    "  " + maxName + "  ",
		"email":   "boundary@example.com",
		"subject": "General enquiry",
		"message": "  " + maxMessage + "  ",
	})
	idStr, _ := m9DecodeContactCreateOK(t, "boundary lengths", w)
	row := m9ContactByID(t, app, m8ParseUUID(t, "boundary id", idStr))
	m6AssertString(t, "boundary name", row.Name, maxName)
	m6AssertString(t, "boundary message", row.Message, maxMessage)
	if got := tableCount(t, app.pool, "contact_messages"); got != 1 {
		t.Errorf("contact rows after valid boundary = %d, want 1", got)
	}
	app.notifier.WaitTemplate(t, notify.TemplateContactAck, 1)
}

func TestM9ContactRateLimit(t *testing.T) {
	app := newM3App(t, nil)
	for i := 0; i < 5; i++ {
		w := m9SubmitContact(t, app, m9ContactBody())
		m9DecodeContactCreateOK(t, "submit "+strconv.Itoa(i), w)
	}
	app.notifier.WaitTemplate(t, notify.TemplateContactAck, 5)

	w := m9SubmitContact(t, app, m9ContactBody())
	env := m7ExpectError(t, "6th contact submission", w, http.StatusTooManyRequests, response.CodeRateLimited, "too many requests, please try again later")
	if len(env.Error.Details) != 0 {
		t.Errorf("rate limit details = %v, want none", m6DetailStrings(env.Error.Details))
	}
	retryAfter := w.Header().Get("Retry-After")
	seconds, err := strconv.Atoi(retryAfter)
	if err != nil || seconds < 1 {
		t.Errorf("Retry-After = %q, want integer >= 1", retryAfter)
	}
	if got := tableCount(t, app.pool, "contact_messages"); got != 5 {
		t.Errorf("contact rows after rate-limited request = %d, want 5", got)
	}
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(notify.TemplateContactAck)); got != 5 {
		t.Errorf("ack emails after rate-limited request = %d, want 5", got)
	}

	// A different client IP has its own budget.
	w = m9SubmitContact(t, app, m9ContactBody(), withRemoteIP("203.0.113.77"))
	m9DecodeContactCreateOK(t, "different IP", w)
	app.notifier.WaitTemplate(t, notify.TemplateContactAck, 6)
	if got := tableCount(t, app.pool, "contact_messages"); got != 6 {
		t.Errorf("contact rows after different IP = %d, want 6", got)
	}
}

func TestM9ContactAckFailureDoesNotFailRequest(t *testing.T) {
	app := newM3App(t, nil)
	app.notifier.Fail(notify.TemplateContactAck, errors.New("smtp down"))

	w := m9SubmitContact(t, app, m9ContactBody(), withRemoteIP("203.0.113.44"))
	idStr, _ := m9DecodeContactCreateOK(t, "contact submit with failing ack", w)
	id := m8ParseUUID(t, "contact id", idStr)

	row := m9ContactByID(t, app, id)
	m6AssertString(t, "stored status", row.Status, "new")
	m6AssertString(t, "stored message", row.Message, "My pizza arrived cold.")

	logs := m9WaitLogs(t, app, `"msg":"notification delivery failed"`, `"job":"contact_acknowledgement"`)
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(notify.TemplateContactAck)); got != 0 {
		t.Errorf("captured ack emails = %d, want 0", got)
	}
	for _, secret := range []string{"ada@example.com", "My pizza arrived cold", "smtp down"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs leaked %q: %s", secret, logs)
		}
	}
}
