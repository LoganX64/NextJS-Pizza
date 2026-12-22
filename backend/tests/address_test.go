package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	m4AddrPassword = "Pizza1234"
	m4AddrPhone    = "+919800098998"
)

type m4AddrDTO struct {
	ID            string   `json:"id"`
	Label         *string  `json:"label"`
	RecipientName string   `json:"recipientName"`
	Phone         string   `json:"phone"`
	Line1         string   `json:"line1"`
	Line2         *string  `json:"line2"`
	City          string   `json:"city"`
	State         string   `json:"state"`
	PostalCode    string   `json:"postalCode"`
	Country       string   `json:"country"`
	Latitude      *float64 `json:"latitude"`
	Longitude     *float64 `json:"longitude"`
	IsDefault     bool     `json:"isDefault"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

type m4AddrDBRow struct {
	ID            uuid.UUID
	UserID        uuid.UUID
	Label         pgtype.Text
	RecipientName string
	Phone         string
	Line1         string
	Line2         pgtype.Text
	City          string
	State         string
	PostalCode    string
	Country       string
	Latitude      pgtype.Text
	Longitude     pgtype.Text
	IsDefault     bool
	DeletedAt     pgtype.Timestamptz
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func m4AddrMinimalInput() map[string]any {
	return map[string]any{
		"recipientName": "Jitin K",
		"phone":         "9800098998",
		"line1":         "12 Silco Street",
		"city":          "New Delhi",
		"state":         "Delhi",
		"postalCode":    "110001",
	}
}

func m4AddrBaseInput() map[string]any {
	return map[string]any{
		"label":         "Home",
		"recipientName": "Jitin K",
		"phone":         "9800098998",
		"line1":         "12 Silco Street",
		"line2":         "Sector 21",
		"city":          "New Delhi",
		"state":         "Delhi",
		"postalCode":    "110001",
	}
}

func m4AddrNewUser(t *testing.T, app *m3App, email string) (m3AuthData, uuid.UUID) {
	t.Helper()
	m3FlushRateLimits(t, app)
	data := registerAndVerify(t, app, email, m4AddrPassword)
	if data.AccessToken == "" {
		t.Fatalf("user %s has empty access token", email)
	}
	userID := m3UserID(t, app.pool, email)
	return data, userID
}

func m4AddrMustUUID(t *testing.T, raw string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", raw, err)
	}
	return id
}

func m4AddrTextPtr(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func m4AddrStrPtrEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func m4AddrFloatPtrEqual(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func m4AddrDTOEqual(a, b m4AddrDTO) bool {
	return a.ID == b.ID &&
		m4AddrStrPtrEqual(a.Label, b.Label) &&
		a.RecipientName == b.RecipientName &&
		a.Phone == b.Phone &&
		a.Line1 == b.Line1 &&
		m4AddrStrPtrEqual(a.Line2, b.Line2) &&
		a.City == b.City &&
		a.State == b.State &&
		a.PostalCode == b.PostalCode &&
		a.Country == b.Country &&
		m4AddrFloatPtrEqual(a.Latitude, b.Latitude) &&
		m4AddrFloatPtrEqual(a.Longitude, b.Longitude) &&
		a.IsDefault == b.IsDefault &&
		a.CreatedAt == b.CreatedAt &&
		a.UpdatedAt == b.UpdatedAt
}

func m4AddrDTOJSON(dto m4AddrDTO) string {
	raw, _ := json.Marshal(dto)
	return string(raw)
}

func m4AddrRequireDTOEqual(t *testing.T, label string, got, want m4AddrDTO) {
	t.Helper()
	if !m4AddrDTOEqual(got, want) {
		t.Errorf("%s mismatch:\n got=%s\nwant=%s", label, m4AddrDTOJSON(got), m4AddrDTOJSON(want))
	}
}

func m4AddrParseTime(t *testing.T, label, raw string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t.Fatalf("%s = %q, not RFC3339: %v", label, raw, err)
	}
	if !strings.HasSuffix(raw, "Z") {
		t.Errorf("%s = %q, want UTC Z suffix", label, raw)
	}
	if parsed.UTC().Format(time.RFC3339) != raw {
		t.Errorf("%s = %q, not canonical UTC RFC3339", label, raw)
	}
	return parsed
}

func m4AddrContainsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func m4AddrAssertAddressKeys(t *testing.T, w *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	expectedKeys := []string{
		"id", "label", "recipientName", "phone", "line1", "line2", "city", "state",
		"postalCode", "country", "latitude", "longitude", "isDefault", "createdAt", "updatedAt",
	}
	var raw map[string]json.RawMessage
	m3DecodeData(t, w, &raw)
	if len(raw) != len(expectedKeys) {
		gotKeys := make([]string, 0, len(raw))
		for k := range raw {
			gotKeys = append(gotKeys, k)
		}
		sort.Strings(gotKeys)
		t.Errorf("address keys = %v, want exactly %v (body=%s)", gotKeys, expectedKeys, w.Body.String())
	}
	for _, key := range expectedKeys {
		if _, ok := raw[key]; !ok {
			t.Errorf("address response missing key %q (body=%s)", key, w.Body.String())
		}
	}
	for key := range raw {
		if !m4AddrContainsString(expectedKeys, key) {
			t.Errorf("address response has unexpected key %q (body=%s)", key, w.Body.String())
		}
	}
	return raw
}

func m4AddrRawIsNull(raw map[string]json.RawMessage, key string) bool {
	return string(bytes.TrimSpace(raw[key])) == "null"
}

func m4AddrRawString(t *testing.T, raw map[string]json.RawMessage, key string) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(raw[key], &s); err != nil {
		t.Fatalf("decode raw %q: %v (raw=%s)", key, err, raw[key])
	}
	return s
}

func m4AddrRawBool(t *testing.T, raw map[string]json.RawMessage, key string) bool {
	t.Helper()
	var b bool
	if err := json.Unmarshal(raw[key], &b); err != nil {
		t.Fatalf("decode raw %q: %v (raw=%s)", key, err, raw[key])
	}
	return b
}

func m4AddrRawFloat(t *testing.T, raw map[string]json.RawMessage, key string) float64 {
	t.Helper()
	var f float64
	if err := json.Unmarshal(raw[key], &f); err != nil {
		t.Fatalf("decode raw %q: %v (raw=%s)", key, err, raw[key])
	}
	return f
}

func m4AddrDecodeAddress(t *testing.T, w *httptest.ResponseRecorder, wantStatus int) m4AddrDTO {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body=%s)", w.Code, wantStatus, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	m4AddrAssertAddressKeys(t, w)
	var dto m4AddrDTO
	m3DecodeData(t, w, &dto)
	id, err := uuid.Parse(dto.ID)
	if err != nil {
		t.Fatalf("address id %q is not a UUID: %v", dto.ID, err)
	}
	if id == uuid.Nil {
		t.Errorf("address id is the nil UUID")
	}
	m4AddrParseTime(t, "createdAt", dto.CreatedAt)
	m4AddrParseTime(t, "updatedAt", dto.UpdatedAt)
	return dto
}

func m4AddrExpectFloatClose(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %.9f, want %.9f (tolerance 1e-6)", label, got, want)
	}
}

func m4AddrExpectFloatPtrClose(t *testing.T, label string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %.9f", label, want)
		return
	}
	m4AddrExpectFloatClose(t, label, *got, want)
}

func m4AddrDBMatchesFloat(dto *float64, dbText *string) bool {
	if dto == nil || dbText == nil {
		return dto == nil && dbText == nil
	}
	v, err := strconv.ParseFloat(*dbText, 64)
	if err != nil {
		return false
	}
	return math.Abs(v-*dto) <= 1e-6
}

func m4AddrQueryInt(t *testing.T, app *m3App, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := app.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("query int failed: %v (sql=%s)", err, query)
	}
	return n
}

func m4AddrActiveCount(t *testing.T, app *m3App, userID uuid.UUID) int64 {
	t.Helper()
	return m4AddrQueryInt(t, app, `SELECT count(*) FROM addresses WHERE user_id = $1 AND deleted_at IS NULL`, userID)
}

func m4AddrDefaultCount(t *testing.T, app *m3App, userID uuid.UUID) int64 {
	t.Helper()
	return m4AddrQueryInt(t, app, `SELECT count(*) FROM addresses WHERE user_id = $1 AND deleted_at IS NULL AND is_default`, userID)
}

func m4AddrUUIDs(t *testing.T, app *m3App, query string, args ...any) []uuid.UUID {
	t.Helper()
	rows, err := app.pool.Query(context.Background(), query, args...)
	if err != nil {
		t.Fatalf("query uuids failed: %v (sql=%s)", err, query)
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan uuid failed: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate uuids failed: %v", err)
	}
	return ids
}

func m4AddrDefaultIDs(t *testing.T, app *m3App, userID uuid.UUID) []uuid.UUID {
	t.Helper()
	return m4AddrUUIDs(t, app, `SELECT id FROM addresses WHERE user_id = $1 AND deleted_at IS NULL AND is_default ORDER BY id`, userID)
}

func m4AddrOldestActiveID(t *testing.T, app *m3App, userID uuid.UUID, exclude *uuid.UUID) *uuid.UUID {
	t.Helper()
	query := `SELECT id FROM addresses WHERE user_id = $1 AND deleted_at IS NULL`
	args := []any{userID}
	if exclude != nil {
		query += ` AND id <> $2`
		args = append(args, *exclude)
	}
	query += ` ORDER BY created_at ASC, id ASC LIMIT 1`
	var id uuid.UUID
	err := app.pool.QueryRow(context.Background(), query, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		t.Fatalf("oldest active address query failed: %v", err)
	}
	return &id
}

func m4AddrExpectDefaultIs(t *testing.T, app *m3App, userID uuid.UUID, wantID string) {
	t.Helper()
	if got := m4AddrDefaultCount(t, app, userID); got != 1 {
		t.Fatalf("active default count = %d, want 1", got)
	}
	ids := m4AddrDefaultIDs(t, app, userID)
	if len(ids) != 1 || ids[0].String() != wantID {
		t.Fatalf("default ids = %v, want exactly [%s]", ids, wantID)
	}
}

func m4AddrDBRowByID(t *testing.T, app *m3App, id string) m4AddrDBRow {
	t.Helper()
	uid, err := uuid.Parse(id)
	if err != nil {
		t.Fatalf("parse address id %q: %v", id, err)
	}
	var row m4AddrDBRow
	err = app.pool.QueryRow(context.Background(), `
		SELECT id, user_id, label, recipient_name, phone, line1, line2, city, state,
		       postal_code, country, latitude::text, longitude::text, is_default,
		       deleted_at, created_at, updated_at
		FROM addresses
		WHERE id = $1`, uid).Scan(
		&row.ID, &row.UserID, &row.Label, &row.RecipientName, &row.Phone,
		&row.Line1, &row.Line2, &row.City, &row.State, &row.PostalCode,
		&row.Country, &row.Latitude, &row.Longitude, &row.IsDefault,
		&row.DeletedAt, &row.CreatedAt, &row.UpdatedAt,
	)
	if err != nil {
		t.Fatalf("load address row %s: %v", id, err)
	}
	return row
}

func m4AddrRowsEqual(a, b m4AddrDBRow) bool {
	if a.ID != b.ID || a.UserID != b.UserID {
		return false
	}
	if a.Label != b.Label || a.Line2 != b.Line2 || a.Latitude != b.Latitude || a.Longitude != b.Longitude {
		return false
	}
	if a.RecipientName != b.RecipientName || a.Phone != b.Phone || a.Line1 != b.Line1 ||
		a.City != b.City || a.State != b.State || a.PostalCode != b.PostalCode ||
		a.Country != b.Country || a.IsDefault != b.IsDefault {
		return false
	}
	if a.DeletedAt.Valid != b.DeletedAt.Valid {
		return false
	}
	if a.DeletedAt.Valid && !a.DeletedAt.Time.Equal(b.DeletedAt.Time) {
		return false
	}
	return a.CreatedAt.Equal(b.CreatedAt) && a.UpdatedAt.Equal(b.UpdatedAt)
}

func m4AddrExpectRowsEqual(t *testing.T, label string, got, want m4AddrDBRow) {
	t.Helper()
	if !m4AddrRowsEqual(got, want) {
		t.Errorf("%s: database row changed\n got=%+v\nwant=%+v", label, got, want)
	}
}

func m4AddrExpectDTOMatchesDB(t *testing.T, app *m3App, dto m4AddrDTO) {
	t.Helper()
	row := m4AddrDBRowByID(t, app, dto.ID)
	if !m4AddrStrPtrEqual(dto.Label, m4AddrTextPtr(row.Label)) {
		t.Errorf("DB label = %v, DTO label = %v", m4AddrTextPtr(row.Label), dto.Label)
	}
	if dto.RecipientName != row.RecipientName {
		t.Errorf("DB recipientName = %q, DTO = %q", row.RecipientName, dto.RecipientName)
	}
	if dto.Phone != row.Phone {
		t.Errorf("DB phone = %q, DTO = %q", row.Phone, dto.Phone)
	}
	if dto.Line1 != row.Line1 {
		t.Errorf("DB line1 = %q, DTO = %q", row.Line1, dto.Line1)
	}
	if !m4AddrStrPtrEqual(dto.Line2, m4AddrTextPtr(row.Line2)) {
		t.Errorf("DB line2 = %v, DTO line2 = %v", m4AddrTextPtr(row.Line2), dto.Line2)
	}
	if dto.City != row.City {
		t.Errorf("DB city = %q, DTO = %q", row.City, dto.City)
	}
	if dto.State != row.State {
		t.Errorf("DB state = %q, DTO = %q", row.State, dto.State)
	}
	if dto.PostalCode != row.PostalCode {
		t.Errorf("DB postalCode = %q, DTO = %q", row.PostalCode, dto.PostalCode)
	}
	if dto.Country != row.Country {
		t.Errorf("DB country = %q, DTO = %q", row.Country, dto.Country)
	}
	if !m4AddrDBMatchesFloat(dto.Latitude, m4AddrTextPtr(row.Latitude)) {
		t.Errorf("DB latitude = %v, DTO latitude = %v", m4AddrTextPtr(row.Latitude), dto.Latitude)
	}
	if !m4AddrDBMatchesFloat(dto.Longitude, m4AddrTextPtr(row.Longitude)) {
		t.Errorf("DB longitude = %v, DTO longitude = %v", m4AddrTextPtr(row.Longitude), dto.Longitude)
	}
	if dto.IsDefault != row.IsDefault {
		t.Errorf("DB isDefault = %t, DTO = %t", row.IsDefault, dto.IsDefault)
	}
	if row.DeletedAt.Valid {
		t.Errorf("address %s is unexpectedly soft-deleted", dto.ID)
	}
	if got := row.CreatedAt.UTC().Format(time.RFC3339); got != dto.CreatedAt {
		t.Errorf("DB createdAt = %q, DTO createdAt = %q", got, dto.CreatedAt)
	}
	if got := row.UpdatedAt.UTC().Format(time.RFC3339); got != dto.UpdatedAt {
		t.Errorf("DB updatedAt = %q, DTO updatedAt = %q", got, dto.UpdatedAt)
	}
}

func m4AddrExpectDetailFields(t *testing.T, env response.ErrorResponse, want ...string) {
	t.Helper()
	got := make([]string, 0, len(env.Error.Details))
	for _, d := range env.Error.Details {
		if d.Issue == "" {
			t.Errorf("detail for field %q has empty issue", d.Field)
		}
		got = append(got, d.Field)
	}
	ws := append([]string(nil), want...)
	sort.Strings(got)
	sort.Strings(ws)
	if strings.Join(got, ",") != strings.Join(ws, ",") {
		t.Fatalf("error detail fields = %v, want %v (details=%+v)", got, ws, env.Error.Details)
	}
}

// --- HTTP helpers ------------------------------------------------------------

func m4AddrCreate(t *testing.T, app *m3App, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/addresses", body, withBearer(token))
}

func m4AddrCreate201(t *testing.T, app *m3App, token string, body any) m4AddrDTO {
	t.Helper()
	w := m4AddrCreate(t, app, token, body)
	dto := m4AddrDecodeAddress(t, w, http.StatusCreated)
	m4AddrExpectDTOMatchesDB(t, app, dto)
	return dto
}

func m4AddrGet(t *testing.T, app *m3App, token, id string) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodGet, "/api/v1/addresses/"+id, nil, withBearer(token))
}

func m4AddrGetOK(t *testing.T, app *m3App, token, id string) m4AddrDTO {
	t.Helper()
	w := m4AddrGet(t, app, token, id)
	return m4AddrDecodeAddress(t, w, http.StatusOK)
}

func m4AddrPatch(t *testing.T, app *m3App, token, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPatch, "/api/v1/addresses/"+id, body, withBearer(token))
}

func m4AddrPatchOK(t *testing.T, app *m3App, token, id string, body any) m4AddrDTO {
	t.Helper()
	w := m4AddrPatch(t, app, token, id, body)
	dto := m4AddrDecodeAddress(t, w, http.StatusOK)
	if dto.ID != id {
		t.Errorf("PATCH response id = %q, want %q", dto.ID, id)
	}
	m4AddrExpectDTOMatchesDB(t, app, dto)
	return dto
}

func m4AddrDeleteReq(t *testing.T, app *m3App, token, id string) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodDelete, "/api/v1/addresses/"+id, nil, withBearer(token))
}

func m4AddrSetDefaultReq(t *testing.T, app *m3App, token, id string) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPut, "/api/v1/addresses/"+id+"/default", nil, withBearer(token))
}

func m4AddrSetDefaultOK(t *testing.T, app *m3App, token, id string) m4AddrDTO {
	t.Helper()
	w := m4AddrSetDefaultReq(t, app, token, id)
	dto := m4AddrDecodeAddress(t, w, http.StatusOK)
	if dto.ID != id {
		t.Errorf("set-default response id = %q, want %q", dto.ID, id)
	}
	if !dto.IsDefault {
		t.Errorf("set-default response isDefault = false, want true")
	}
	m4AddrExpectDTOMatchesDB(t, app, dto)
	return dto
}

func m4AddrListReq(t *testing.T, app *m3App, token string) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodGet, "/api/v1/addresses", nil, withBearer(token))
}

func m4AddrListData(t *testing.T, w *httptest.ResponseRecorder) ([]m4AddrDTO, int, string) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200 (body=%s)", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("list Cache-Control = %q, want no-store", got)
	}
	var env struct {
		Data json.RawMessage `json:"data"`
		Meta struct {
			Count int `json:"count"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode list envelope: %v (body=%s)", err, w.Body.String())
	}
	raw := string(bytes.TrimSpace(env.Data))
	if raw == "" || raw == "null" {
		return nil, env.Meta.Count, raw
	}
	var items []m4AddrDTO
	if err := json.Unmarshal(env.Data, &items); err != nil {
		t.Fatalf("decode list items: %v (data=%s)", err, raw)
	}
	return items, env.Meta.Count, raw
}

func m4AddrListOK(t *testing.T, app *m3App, token string) ([]m4AddrDTO, int, string) {
	t.Helper()
	w := m4AddrListReq(t, app, token)
	return m4AddrListData(t, w)
}

func m4AddrRequireGetEquals(t *testing.T, app *m3App, token string, want m4AddrDTO) {
	t.Helper()
	got := m4AddrGetOK(t, app, token, want.ID)
	m4AddrRequireDTOEqual(t, "GET after update", got, want)
}

func m4AddrCheckUpdateTimes(t *testing.T, got, prev m4AddrDTO) {
	t.Helper()
	if got.CreatedAt != prev.CreatedAt {
		t.Errorf("createdAt changed: got %q, want %q", got.CreatedAt, prev.CreatedAt)
	}
	prevUpdate := m4AddrParseTime(t, "previous updatedAt", prev.UpdatedAt)
	gotUpdate := m4AddrParseTime(t, "updatedAt", got.UpdatedAt)
	if gotUpdate.Before(prevUpdate) {
		t.Errorf("updatedAt moved backwards: got %s, previous %s", got.UpdatedAt, prev.UpdatedAt)
	}
}

// m4AddrServe performs an HTTP request against the server handler without
// touching *testing.T so it can be called safely from goroutines.
func m4AddrServe(handler http.Handler, method, path, token string, body []byte) (int, []byte) {
	var req *http.Request
	if body != nil {
		req = httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.RemoteAddr = "198.51.100.10:43210"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w.Code, append([]byte(nil), w.Body.Bytes()...)
}

func m4AddrListIDs(items []m4AddrDTO) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

func m4AddrStringIDsEqual(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	gs := append([]string(nil), got...)
	ws := append([]string(nil), want...)
	sort.Strings(gs)
	sort.Strings(ws)
	for i := range gs {
		if gs[i] != ws[i] {
			return false
		}
	}
	return true
}

// --- Tests -------------------------------------------------------------------

func TestM4AddrAnonymousAccess(t *testing.T) {
	app := newM3App(t, nil)
	id := uuid.NewString()
	routes := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"list", http.MethodGet, "/api/v1/addresses", nil},
		{"create", http.MethodPost, "/api/v1/addresses", m4AddrBaseInput()},
		{"get", http.MethodGet, "/api/v1/addresses/" + id, nil},
		{"update", http.MethodPatch, "/api/v1/addresses/" + id, map[string]any{"recipientName": "Updated"}},
		{"delete", http.MethodDelete, "/api/v1/addresses/" + id, nil},
		{"set-default", http.MethodPut, "/api/v1/addresses/" + id + "/default", nil},
	}
	authCases := []struct {
		name string
		opt  m3Opt
	}{
		{"no token", nil},
		{"invalid token", withBearer("not-a-jwt")},
		{"malformed scheme", withHeader("Authorization", "Basic dXNlcjpwYXNz")},
		{"missing token after bearer", withHeader("Authorization", "Bearer")},
	}

	for _, route := range routes {
		for _, authCase := range authCases {
			t.Run(route.name+"/"+authCase.name, func(t *testing.T) {
				var opts []m3Opt
				if authCase.opt != nil {
					opts = append(opts, authCase.opt)
				}
				w := app.do(t, route.method, route.path, route.body, opts...)
				env := m3ExpectError(t, w, http.StatusUnauthorized, response.CodeUnauthenticated)
				if env.Error.Message == "" {
					t.Errorf("401 envelope has empty message")
				}
				if got := w.Header().Get("Cache-Control"); got != "no-store" {
					t.Errorf("Cache-Control = %q, want no-store", got)
				}
			})
		}
	}

	if got := m4AddrQueryInt(t, app, `SELECT count(*) FROM addresses`); got != 0 {
		t.Errorf("addresses rows = %d after anonymous requests, want 0", got)
	}
}

func TestM4AddrCreateMinimalAndFirstDefault(t *testing.T) {
	app := newM3App(t, nil)
	userA, userAID := m4AddrNewUser(t, app, "m4addr.minimal@example.com")

	w := m4AddrCreate(t, app, userA.AccessToken, m4AddrMinimalInput())
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body=%s)", w.Code, w.Body.String())
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("create Cache-Control = %q, want no-store", got)
	}
	raw := m4AddrAssertAddressKeys(t, w)
	for _, key := range []string{"label", "line2", "latitude", "longitude"} {
		if !m4AddrRawIsNull(raw, key) {
			t.Errorf("minimal create %s = %s, want null", key, raw[key])
		}
	}
	if got := m4AddrRawString(t, raw, "phone"); got != m4AddrPhone {
		t.Errorf("raw phone = %q, want %q", got, m4AddrPhone)
	}
	if got := m4AddrRawString(t, raw, "country"); got != "IN" {
		t.Errorf("raw country = %q, want IN", got)
	}
	if got := m4AddrRawBool(t, raw, "isDefault"); !got {
		t.Errorf("raw isDefault = false, want true for first address")
	}

	dto := m4AddrDecodeAddress(t, w, http.StatusCreated)
	if dto.Label != nil {
		t.Errorf("label = %v, want nil", *dto.Label)
	}
	if dto.RecipientName != "Jitin K" {
		t.Errorf("recipientName = %q, want Jitin K", dto.RecipientName)
	}
	if dto.Phone != m4AddrPhone {
		t.Errorf("phone = %q, want %q", dto.Phone, m4AddrPhone)
	}
	if dto.Line1 != "12 Silco Street" {
		t.Errorf("line1 = %q, want 12 Silco Street", dto.Line1)
	}
	if dto.Line2 != nil {
		t.Errorf("line2 = %v, want nil", *dto.Line2)
	}
	if dto.City != "New Delhi" || dto.State != "Delhi" || dto.PostalCode != "110001" {
		t.Errorf("city/state/postalCode = %q/%q/%q, want New Delhi/Delhi/110001", dto.City, dto.State, dto.PostalCode)
	}
	if dto.Country != "IN" {
		t.Errorf("country = %q, want IN", dto.Country)
	}
	if dto.Latitude != nil || dto.Longitude != nil {
		t.Errorf("latitude/longitude = %v/%v, want nil/nil", dto.Latitude, dto.Longitude)
	}
	if !dto.IsDefault {
		t.Errorf("isDefault = false, want true for first address")
	}
	created := m4AddrParseTime(t, "createdAt", dto.CreatedAt)
	updated := m4AddrParseTime(t, "updatedAt", dto.UpdatedAt)
	if updated.Before(created) {
		t.Errorf("updatedAt %s is before createdAt %s", dto.UpdatedAt, dto.CreatedAt)
	}
	m4AddrExpectDTOMatchesDB(t, app, dto)

	row := m4AddrDBRowByID(t, app, dto.ID)
	if row.UserID != userAID {
		t.Errorf("DB user_id = %s, want %s", row.UserID, userAID)
	}
	if row.Label.Valid || row.Line2.Valid || row.Latitude.Valid || row.Longitude.Valid {
		t.Errorf("DB nullable fields should be NULL: label=%v line2=%v lat=%v lon=%v", row.Label, row.Line2, row.Latitude, row.Longitude)
	}
	if row.DeletedAt.Valid {
		t.Errorf("new address has deleted_at set")
	}

	// A first address is the default even when the client explicitly sends false.
	userB, userBID := m4AddrNewUser(t, app, "m4addr.first.false@example.com")
	bodyB := m4AddrMinimalInput()
	bodyB["isDefault"] = false
	dtoB := m4AddrCreate201(t, app, userB.AccessToken, bodyB)
	if !dtoB.IsDefault {
		t.Errorf("first address with isDefault:false returned isDefault = false, want true")
	}
	m4AddrExpectDefaultIs(t, app, userBID, dtoB.ID)
}

func TestM4AddrCreateFullPayloadAndTrims(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.full@example.com")

	full := map[string]any{
		"label":         "  Home  ",
		"recipientName": "  Jitin K  ",
		"phone":         "+919800098998",
		"line1":         "  12 Silco Street  ",
		"line2":         "   ",
		"city":          "  New Delhi  ",
		"state":         "  Delhi  ",
		"postalCode":    "  110001  ",
		"country":       " IN ",
		"latitude":      28.6139,
		"longitude":     77.209,
		"isDefault":     true,
	}
	w := m4AddrCreate(t, app, user.AccessToken, full)
	if w.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body=%s)", w.Code, w.Body.String())
	}
	raw := m4AddrAssertAddressKeys(t, w)
	if !m4AddrRawIsNull(raw, "line2") {
		t.Errorf("whitespace line2 raw = %s, want null", raw["line2"])
	}
	if got := m4AddrRawString(t, raw, "label"); got != "Home" {
		t.Errorf("raw label = %q, want Home", got)
	}
	m4AddrExpectFloatClose(t, "raw latitude", m4AddrRawFloat(t, raw, "latitude"), 28.6139)
	m4AddrExpectFloatClose(t, "raw longitude", m4AddrRawFloat(t, raw, "longitude"), 77.209)

	dto := m4AddrDecodeAddress(t, w, http.StatusCreated)
	if dto.Label == nil || *dto.Label != "Home" {
		t.Errorf("label = %v, want Home", dto.Label)
	}
	if dto.RecipientName != "Jitin K" {
		t.Errorf("recipientName = %q, want Jitin K", dto.RecipientName)
	}
	if dto.Phone != m4AddrPhone {
		t.Errorf("phone = %q, want %q", dto.Phone, m4AddrPhone)
	}
	if dto.Line1 != "12 Silco Street" {
		t.Errorf("line1 = %q, want 12 Silco Street", dto.Line1)
	}
	if dto.Line2 != nil {
		t.Errorf("line2 = %v, want nil", dto.Line2)
	}
	if dto.City != "New Delhi" || dto.State != "Delhi" || dto.PostalCode != "110001" || dto.Country != "IN" {
		t.Errorf("city/state/postal/country = %q/%q/%q/%q, want trimmed values", dto.City, dto.State, dto.PostalCode, dto.Country)
	}
	m4AddrExpectFloatPtrClose(t, "latitude", dto.Latitude, 28.6139)
	m4AddrExpectFloatPtrClose(t, "longitude", dto.Longitude, 77.209)
	if !dto.IsDefault {
		t.Errorf("isDefault = false, want true")
	}
	m4AddrExpectDTOMatchesDB(t, app, dto)
	row := m4AddrDBRowByID(t, app, dto.ID)
	if row.UserID != userID {
		t.Errorf("DB user_id = %s, want %s", row.UserID, userID)
	}
	if row.Label.Valid && row.Label.String != "Home" {
		t.Errorf("DB label = %q, want Home", row.Label.String)
	}
	if row.Line2.Valid {
		t.Errorf("DB line2 = %q, want NULL", row.Line2.String)
	}
	if !row.Latitude.Valid || !row.Longitude.Valid {
		t.Errorf("DB latitude/longitude not set: %v/%v", row.Latitude, row.Longitude)
	}

	// Non-empty line2 is trimmed and survives; omitted country defaults to IN.
	second := m4AddrBaseInput()
	second["label"] = "  Work  "
	second["line2"] = "  Sector 21  "
	second["isDefault"] = false
	dto2 := m4AddrCreate201(t, app, user.AccessToken, second)
	if dto2.Label == nil || *dto2.Label != "Work" {
		t.Errorf("second label = %v, want Work", dto2.Label)
	}
	if dto2.Line2 == nil || *dto2.Line2 != "Sector 21" {
		t.Errorf("second line2 = %v, want Sector 21", dto2.Line2)
	}
	if dto2.Country != "IN" {
		t.Errorf("second country = %q, want IN", dto2.Country)
	}
	if dto2.IsDefault {
		t.Errorf("second address isDefault = true, want false")
	}
	if dto2.Latitude != nil || dto2.Longitude != nil {
		t.Errorf("second lat/lon = %v/%v, want nil", dto2.Latitude, dto2.Longitude)
	}

	// Boundary coordinates are accepted.
	boundary := m4AddrMinimalInput()
	boundary["latitude"] = 90
	boundary["longitude"] = -180
	dto3 := m4AddrCreate201(t, app, user.AccessToken, boundary)
	m4AddrExpectFloatPtrClose(t, "boundary latitude", dto3.Latitude, 90)
	m4AddrExpectFloatPtrClose(t, "boundary longitude", dto3.Longitude, -180)
}

func TestM4AddrCreatePhoneNormalization(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.phone@example.com")

	formats := []string{"9800098998", "+919800098998", "09800098998"}
	ids := make([]string, 0, len(formats))
	for i, rawPhone := range formats {
		t.Run(rawPhone, func(t *testing.T) {
			body := m4AddrMinimalInput()
			body["phone"] = rawPhone
			body["isDefault"] = false
			dto := m4AddrCreate201(t, app, user.AccessToken, body)
			if dto.Phone != m4AddrPhone {
				t.Errorf("phone = %q, want %q", dto.Phone, m4AddrPhone)
			}
			wantDefault := i == 0
			if dto.IsDefault != wantDefault {
				t.Errorf("isDefault = %t, want %t", dto.IsDefault, wantDefault)
			}
			row := m4AddrDBRowByID(t, app, dto.ID)
			if row.Phone != m4AddrPhone {
				t.Errorf("DB phone = %q, want %q", row.Phone, m4AddrPhone)
			}
			if row.UserID != userID {
				t.Errorf("DB user_id = %s, want %s", row.UserID, userID)
			}
			ids = append(ids, dto.ID)
		})
	}
	if len(ids) != 3 {
		t.Fatalf("created addresses = %d, want 3", len(ids))
	}
	if got := m4AddrActiveCount(t, app, userID); got != 3 {
		t.Errorf("active addresses = %d, want 3", got)
	}
	m4AddrExpectDefaultIs(t, app, userID, ids[0])
}

func TestM4AddrCreateValidationErrors(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.validation@example.com")
	token := user.AccessToken

	t.Run("required missing blank null", func(t *testing.T) {
		required := []string{"recipientName", "phone", "line1", "city", "state", "postalCode"}
		for _, field := range required {
			for _, variant := range []struct {
				name   string
				mutate func(map[string]any)
			}{
				{"missing", func(b map[string]any) { delete(b, field) }},
				{"blank", func(b map[string]any) { b[field] = "   " }},
				{"null", func(b map[string]any) { b[field] = nil }},
			} {
				t.Run(field+"/"+variant.name, func(t *testing.T) {
					body := m4AddrMinimalInput()
					variant.mutate(body)
					w := m4AddrCreate(t, app, token, body)
					env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
					m4AddrExpectDetailFields(t, env, field)
				})
			}
		}
	})

	t.Run("invalid pin format", func(t *testing.T) {
		for _, pin := range []string{"12345", "11000a", "", "   ", "1100011"} {
			t.Run(fmt.Sprintf("pin=%q", pin), func(t *testing.T) {
				body := m4AddrMinimalInput()
				body["postalCode"] = pin
				w := m4AddrCreate(t, app, token, body)
				env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
				m4AddrExpectDetailFields(t, env, "postalCode")
			})
		}
	})

	t.Run("invalid phone", func(t *testing.T) {
		for _, phone := range []string{"12345", "1234567890", "abcdefghij", "+911234567890", "98000abc98"} {
			t.Run(phone, func(t *testing.T) {
				body := m4AddrMinimalInput()
				body["phone"] = phone
				w := m4AddrCreate(t, app, token, body)
				env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
				m4AddrExpectDetailFields(t, env, "phone")
			})
		}
	})

	t.Run("invalid coordinates", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(map[string]any)
			fields []string
		}{
			{"latitude high", func(b map[string]any) { b["latitude"] = 91 }, []string{"latitude"}},
			{"latitude low", func(b map[string]any) { b["latitude"] = -91 }, []string{"latitude"}},
			{"longitude high", func(b map[string]any) { b["longitude"] = 181 }, []string{"longitude"}},
			{"longitude low", func(b map[string]any) { b["longitude"] = -181 }, []string{"longitude"}},
			{"both", func(b map[string]any) { b["latitude"] = 91; b["longitude"] = 181 }, []string{"latitude", "longitude"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				body := m4AddrMinimalInput()
				tc.mutate(body)
				w := m4AddrCreate(t, app, token, body)
				env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
				m4AddrExpectDetailFields(t, env, tc.fields...)
			})
		}
	})

	t.Run("unknown fields", func(t *testing.T) {
		unknowns := []struct {
			name  string
			key   string
			value any
		}{
			{"userId", "userId", uuid.NewString()},
			{"email", "email", "other@example.com"},
			{"extra", "unexpected", true},
		}
		for _, tc := range unknowns {
			t.Run(tc.name, func(t *testing.T) {
				body := m4AddrMinimalInput()
				body[tc.key] = tc.value
				w := m4AddrCreate(t, app, token, body)
				m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
			})
		}
	})

	t.Run("malformed or empty bodies", func(t *testing.T) {
		bodies := []string{
			"{not-json",
			"",
			"   ",
			"[]",
			`{"recipientName":"Jitin K"} {"recipientName":"Other"}`,
		}
		for i, raw := range bodies {
			t.Run(fmt.Sprintf("body-%d", i), func(t *testing.T) {
				w := m4AddrCreate(t, app, token, raw)
				m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
			})
		}
	})

	t.Run("wrong types", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(map[string]any)
		}{
			{"label number", func(b map[string]any) { b["label"] = 123 }},
			{"phone number", func(b map[string]any) { b["phone"] = 9800098998 }},
			{"latitude string", func(b map[string]any) { b["latitude"] = "28.6" }},
			{"longitude bool", func(b map[string]any) { b["longitude"] = true }},
			{"isDefault string", func(b map[string]any) { b["isDefault"] = "true" }},
			{"postalCode number", func(b map[string]any) { b["postalCode"] = 110001 }},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				body := m4AddrMinimalInput()
				tc.mutate(body)
				w := m4AddrCreate(t, app, token, body)
				m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
			})
		}
	})

	t.Run("empty object", func(t *testing.T) {
		w := m4AddrCreate(t, app, token, map[string]any{})
		env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		m4AddrExpectDetailFields(t, env, "recipientName", "phone", "line1", "city", "state", "postalCode")
	})

	if got := m4AddrActiveCount(t, app, userID); got != 0 {
		t.Errorf("active addresses after failed creates = %d, want 0", got)
	}
}

func TestM4AddrCreateServiceability(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.serviceable@example.com")
	token := user.AccessToken

	rejected := []struct {
		name       string
		state      string
		postalCode string
		status     int
		code       string
		fields     []string
	}{
		{"non-delhi pin", "Delhi", "400001", http.StatusUnprocessableEntity, response.CodeDeliveryNotServiceable, []string{"postalCode"}},
		{"maharashtra", "Maharashtra", "110001", http.StatusUnprocessableEntity, response.CodeDeliveryNotServiceable, []string{"state"}},
		{"haryana", "Haryana", "110001", http.StatusUnprocessableEntity, response.CodeDeliveryNotServiceable, []string{"state"}},
		{"mumbai pin", "Mumbai", "400001", http.StatusUnprocessableEntity, response.CodeDeliveryNotServiceable, []string{"state", "postalCode"}},
		{"padded maharashtra", "  Maharashtra  ", "110001", http.StatusUnprocessableEntity, response.CodeDeliveryNotServiceable, []string{"state"}},
		{"invalid pin precedes serviceability", "Maharashtra", "123", http.StatusBadRequest, response.CodeValidationError, []string{"postalCode"}},
	}
	for _, tc := range rejected {
		t.Run(tc.name, func(t *testing.T) {
			body := m4AddrMinimalInput()
			body["state"] = tc.state
			body["postalCode"] = tc.postalCode
			w := m4AddrCreate(t, app, token, body)
			env := m3ExpectError(t, w, tc.status, tc.code)
			m4AddrExpectDetailFields(t, env, tc.fields...)
		})
	}
	if got := m4AddrActiveCount(t, app, userID); got != 0 {
		t.Errorf("active addresses after rejected creates = %d, want 0", got)
	}

	accepted := []struct {
		name       string
		state      string
		wantStored string
	}{
		{"lowercase delhi", "delhi", "delhi"},
		{"delhi", "Delhi", "Delhi"},
		{"upper new delhi", "NEW DELHI", "NEW DELHI"},
		{"padded new delhi", "  New Delhi  ", "New Delhi"},
	}
	ids := make([]string, 0, len(accepted))
	for i, tc := range accepted {
		t.Run("accepts/"+tc.name, func(t *testing.T) {
			body := m4AddrMinimalInput()
			body["state"] = tc.state
			dto := m4AddrCreate201(t, app, token, body)
			if dto.State != tc.wantStored {
				t.Errorf("stored state = %q, want %q", dto.State, tc.wantStored)
			}
			if dto.PostalCode != "110001" {
				t.Errorf("postalCode = %q, want 110001", dto.PostalCode)
			}
			wantDefault := i == 0
			if dto.IsDefault != wantDefault {
				t.Errorf("isDefault = %t, want %t", dto.IsDefault, wantDefault)
			}
			row := m4AddrDBRowByID(t, app, dto.ID)
			if row.State != tc.wantStored {
				t.Errorf("DB state = %q, want %q", row.State, tc.wantStored)
			}
			ids = append(ids, dto.ID)
		})
	}
	if got := m4AddrActiveCount(t, app, userID); got != int64(len(accepted)) {
		t.Errorf("active addresses after accepted creates = %d, want %d", got, len(accepted))
	}
	if len(ids) > 0 {
		m4AddrExpectDefaultIs(t, app, userID, ids[0])
	}
}

func TestM4AddrListAndGet(t *testing.T) {
	app := newM3App(t, nil)
	userA, userAID := m4AddrNewUser(t, app, "m4addr.list.a@example.com")
	tokenA := userA.AccessToken

	items, count, raw := m4AddrListOK(t, app, tokenA)
	if raw != "[]" {
		t.Errorf("empty list data raw = %q, want []", raw)
	}
	if count != 0 || len(items) != 0 {
		t.Errorf("empty list meta.count = %d, items = %d, want 0/0", count, len(items))
	}

	body1 := m4AddrBaseInput()
	body1["label"] = "Home"
	dto1 := m4AddrCreate201(t, app, tokenA, body1)
	if !dto1.IsDefault {
		t.Fatalf("first address isDefault = false, want true")
	}
	body2 := m4AddrBaseInput()
	body2["label"] = "Work"
	body2["isDefault"] = false
	dto2 := m4AddrCreate201(t, app, tokenA, body2)
	if dto2.IsDefault {
		t.Fatalf("second address isDefault = true, want false")
	}
	body3 := m4AddrBaseInput()
	body3["label"] = "Parents"
	body3["isDefault"] = true
	dto3 := m4AddrCreate201(t, app, tokenA, body3)
	if !dto3.IsDefault {
		t.Fatalf("third address isDefault = false, want true")
	}

	now1 := m4AddrGetOK(t, app, tokenA, dto1.ID)
	if now1.IsDefault {
		t.Errorf("first address still isDefault after a later default create")
	}
	now2 := m4AddrGetOK(t, app, tokenA, dto2.ID)
	if now2.IsDefault {
		t.Errorf("second address isDefault = true, want false")
	}
	m4AddrExpectDefaultIs(t, app, userAID, dto3.ID)

	items, count, raw = m4AddrListOK(t, app, tokenA)
	if raw == "null" || raw == "" {
		t.Fatalf("non-empty list data raw = %q", raw)
	}
	if count != 3 || len(items) != 3 {
		t.Fatalf("list meta.count = %d, items = %d, want 3/3", count, len(items))
	}
	wantIDs := []string{dto3.ID, dto1.ID, dto2.ID}
	if got := m4AddrListIDs(items); !m4AddrStringIDsEqual(got, wantIDs) {
		t.Errorf("list order = %v, want %v (default first, then created order)", got, wantIDs)
	}
	wantLabels := []string{"Parents", "Home", "Work"}
	for i, item := range items {
		if got := item.ID; got != wantIDs[i] {
			t.Errorf("list[%d].id = %q, want %q", i, got, wantIDs[i])
		}
		if item.Label == nil || *item.Label != wantLabels[i] {
			t.Errorf("list[%d].label = %v, want %q", i, item.Label, wantLabels[i])
		}
		if item.IsDefault != (i == 0) {
			t.Errorf("list[%d].isDefault = %t, want %t", i, item.IsDefault, i == 0)
		}
	}

	userB, userBID := m4AddrNewUser(t, app, "m4addr.list.b@example.com")
	tokenB := userB.AccessToken
	itemsB, countB, rawB := m4AddrListOK(t, app, tokenB)
	if rawB != "[]" || countB != 0 || len(itemsB) != 0 {
		t.Errorf("user B empty list = raw %q count %d items %d, want []/0/0", rawB, countB, len(itemsB))
	}

	bodyB := m4AddrBaseInput()
	bodyB["label"] = "B Home"
	bodyB["line1"] = "5 Other Street"
	dtoB := m4AddrCreate201(t, app, tokenB, bodyB)
	itemsB, countB, _ = m4AddrListOK(t, app, tokenB)
	if countB != 1 || len(itemsB) != 1 || itemsB[0].ID != dtoB.ID {
		t.Errorf("user B list = count %d ids %v, want only %s", countB, m4AddrListIDs(itemsB), dtoB.ID)
	}
	itemsA, countA, _ := m4AddrListOK(t, app, tokenA)
	if countA != 3 || len(itemsA) != 3 {
		t.Errorf("user A list after B create = count %d items %d, want 3/3", countA, len(itemsA))
	}
	for _, id := range m4AddrListIDs(itemsA) {
		if id == dtoB.ID {
			t.Errorf("user A list leaked user B address %s", dtoB.ID)
		}
	}
	if got := m4AddrDefaultCount(t, app, userBID); got != 1 {
		t.Errorf("user B default count = %d, want 1", got)
	}

	got := m4AddrGetOK(t, app, tokenA, dto2.ID)
	m4AddrRequireDTOEqual(t, "GET own address", got, dto2)

	t.Run("get unknown uuid", func(t *testing.T) {
		w := m4AddrGet(t, app, tokenA, uuid.NewString())
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	})
	t.Run("get malformed uuid", func(t *testing.T) {
		for _, rawID := range []string{"not-a-uuid", "123"} {
			w := m4AddrGet(t, app, tokenA, rawID)
			m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
		}
	})
	t.Run("get foreign address", func(t *testing.T) {
		w := m4AddrGet(t, app, tokenB, dto1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	})
}

func TestM4AddrUpdatePartial(t *testing.T) {
	app := newM3App(t, nil)
	user, _ := m4AddrNewUser(t, app, "m4addr.update.partial@example.com")
	token := user.AccessToken

	input := m4AddrBaseInput()
	input["postalCode"] = "110002"
	current := m4AddrCreate201(t, app, token, input)
	m4AddrParseTime(t, "createdAt", current.CreatedAt)

	cases := []struct {
		name  string
		patch map[string]any
		apply func(*m4AddrDTO)
	}{
		{
			name:  "recipientName trimmed",
			patch: map[string]any{"recipientName": "  Ravi Kumar  "},
			apply: func(d *m4AddrDTO) { d.RecipientName = "Ravi Kumar" },
		},
		{
			name:  "line1 trimmed",
			patch: map[string]any{"line1": "  99 Connaught Place  "},
			apply: func(d *m4AddrDTO) { d.Line1 = "99 Connaught Place" },
		},
		{
			name:  "phone normalized",
			patch: map[string]any{"phone": "09876543210"},
			apply: func(d *m4AddrDTO) { d.Phone = "+919876543210" },
		},
		{
			name:  "city trimmed",
			patch: map[string]any{"city": "  South Delhi  "},
			apply: func(d *m4AddrDTO) { d.City = "South Delhi" },
		},
		{
			name:  "state delhi variant",
			patch: map[string]any{"state": "  new delhi  "},
			apply: func(d *m4AddrDTO) { d.State = "new delhi" },
		},
		{
			name:  "postalCode valid",
			patch: map[string]any{"postalCode": "110001"},
			apply: func(d *m4AddrDTO) { d.PostalCode = "110001" },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := m4AddrPatchOK(t, app, token, current.ID, tc.patch)
			expected := current
			tc.apply(&expected)
			expected.UpdatedAt = got.UpdatedAt
			m4AddrRequireDTOEqual(t, "PATCH "+tc.name, got, expected)
			m4AddrCheckUpdateTimes(t, got, current)
			m4AddrRequireGetEquals(t, app, token, got)
			current = got
		})
	}

	if current.RecipientName != "Ravi Kumar" ||
		current.Line1 != "99 Connaught Place" ||
		current.Phone != "+919876543210" ||
		current.City != "South Delhi" ||
		current.State != "new delhi" ||
		current.PostalCode != "110001" {
		t.Errorf("final address fields not preserved as expected: %s", m4AddrDTOJSON(current))
	}
	m4AddrExpectDTOMatchesDB(t, app, current)
}

func TestM4AddrUpdateNullableAndClearing(t *testing.T) {
	app := newM3App(t, nil)
	user, _ := m4AddrNewUser(t, app, "m4addr.update.null@example.com")
	token := user.AccessToken

	input := m4AddrBaseInput()
	input["label"] = "  Work  "
	input["line2"] = "  Floor 2  "
	base := m4AddrCreate201(t, app, token, input)
	if base.Label == nil || *base.Label != "Work" {
		t.Fatalf("base label = %v, want Work", base.Label)
	}
	if base.Line2 == nil || *base.Line2 != "Floor 2" {
		t.Fatalf("base line2 = %v, want Floor 2", base.Line2)
	}
	if base.Latitude != nil || base.Longitude != nil {
		t.Fatalf("base lat/lon = %v/%v, want nil", base.Latitude, base.Longitude)
	}

	withCoords := m4AddrPatchOK(t, app, token, base.ID, map[string]any{
		"latitude":  28.6139,
		"longitude": 77.209,
	})
	m4AddrExpectFloatPtrClose(t, "latitude after set", withCoords.Latitude, 28.6139)
	m4AddrExpectFloatPtrClose(t, "longitude after set", withCoords.Longitude, 77.209)
	if !m4AddrStrPtrEqual(withCoords.Label, base.Label) || !m4AddrStrPtrEqual(withCoords.Line2, base.Line2) {
		t.Errorf("setting coordinates changed label/line2: label=%v line2=%v", withCoords.Label, withCoords.Line2)
	}
	m4AddrCheckUpdateTimes(t, withCoords, base)
	m4AddrCheckUpdateTimes(t, m4AddrGetOK(t, app, token, base.ID), withCoords)

	cleared := m4AddrPatchOK(t, app, token, base.ID, map[string]any{
		"label":     nil,
		"line2":     nil,
		"latitude":  nil,
		"longitude": nil,
	})
	if cleared.Label != nil || cleared.Line2 != nil || cleared.Latitude != nil || cleared.Longitude != nil {
		t.Errorf("nullable fields not cleared: label=%v line2=%v lat=%v lon=%v", cleared.Label, cleared.Line2, cleared.Latitude, cleared.Longitude)
	}
	if cleared.RecipientName != withCoords.RecipientName || cleared.Phone != withCoords.Phone ||
		cleared.Line1 != withCoords.Line1 || cleared.City != withCoords.City ||
		cleared.State != withCoords.State || cleared.PostalCode != withCoords.PostalCode {
		t.Errorf("clearing nullable fields changed non-nullable fields: %s", m4AddrDTOJSON(cleared))
	}
	row := m4AddrDBRowByID(t, app, base.ID)
	if row.Label.Valid || row.Line2.Valid || row.Latitude.Valid || row.Longitude.Valid {
		t.Errorf("DB nullable fields not NULL after clearing: label=%v line2=%v lat=%v lon=%v", row.Label, row.Line2, row.Latitude, row.Longitude)
	}

	w := m4AddrGet(t, app, token, base.ID)
	if w.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body=%s", w.Code, w.Body.String())
	}
	raw := m4AddrAssertAddressKeys(t, w)
	for _, key := range []string{"label", "line2", "latitude", "longitude"} {
		if !m4AddrRawIsNull(raw, key) {
			t.Errorf("GET %s = %s after clearing, want null", key, raw[key])
		}
	}
	got := m4AddrDecodeAddress(t, w, http.StatusOK)
	m4AddrRequireDTOEqual(t, "GET after clearing", got, cleared)
}

func TestM4AddrUpdateValidation(t *testing.T) {
	app := newM3App(t, nil)
	user, _ := m4AddrNewUser(t, app, "m4addr.update.validation@example.com")
	token := user.AccessToken
	original := m4AddrCreate201(t, app, token, m4AddrBaseInput())
	before := m4AddrDBRowByID(t, app, original.ID)

	t.Run("null on non-nullable", func(t *testing.T) {
		fields := []string{"recipientName", "phone", "line1", "city", "state", "postalCode", "country", "isDefault"}
		for _, field := range fields {
			t.Run(field, func(t *testing.T) {
				w := m4AddrPatch(t, app, token, original.ID, map[string]any{field: nil})
				env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
				m4AddrExpectDetailFields(t, env, field)
			})
		}
	})

	t.Run("empty or blank required", func(t *testing.T) {
		fields := []string{"recipientName", "phone", "line1", "city", "state", "postalCode", "country"}
		for _, field := range fields {
			for _, variant := range []struct {
				name  string
				value string
			}{
				{"empty", ""},
				{"blank", "   "},
			} {
				t.Run(field+"/"+variant.name, func(t *testing.T) {
					w := m4AddrPatch(t, app, token, original.ID, map[string]any{field: variant.value})
					env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
					m4AddrExpectDetailFields(t, env, field)
				})
			}
		}
	})

	t.Run("wrong types", func(t *testing.T) {
		cases := []struct {
			field string
			value any
		}{
			{"isDefault", "yes"},
			{"latitude", "28.6"},
			{"longitude", true},
			{"label", 123},
			{"line2", 456},
			{"recipientName", 789},
			{"city", []string{"New Delhi"}},
		}
		for _, tc := range cases {
			t.Run(tc.field, func(t *testing.T) {
				w := m4AddrPatch(t, app, token, original.ID, map[string]any{tc.field: tc.value})
				env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
				m4AddrExpectDetailFields(t, env, tc.field)
			})
		}
	})

	t.Run("unknown fields", func(t *testing.T) {
		bodies := []map[string]any{
			{"userId": uuid.NewString()},
			{"email": "other@example.com"},
			{"phoneVerified": true},
		}
		for i, body := range bodies {
			t.Run(fmt.Sprintf("unknown-%d", i), func(t *testing.T) {
				w := m4AddrPatch(t, app, token, original.ID, body)
				m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
			})
		}
	})

	t.Run("empty object", func(t *testing.T) {
		w := m4AddrPatch(t, app, token, original.ID, map[string]any{})
		env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		m4AddrExpectDetailFields(t, env, "body")
	})

	t.Run("null body", func(t *testing.T) {
		w := m4AddrPatch(t, app, token, original.ID, "null")
		env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		m4AddrExpectDetailFields(t, env, "body")
	})

	t.Run("malformed bodies", func(t *testing.T) {
		bodies := []string{
			"{not-json",
			"",
			"   ",
			"[]",
			`{"city":"New Delhi"} {"city":"Other"}`,
		}
		for i, raw := range bodies {
			t.Run(fmt.Sprintf("malformed-%d", i), func(t *testing.T) {
				w := m4AddrPatch(t, app, token, original.ID, raw)
				m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
			})
		}
	})

	t.Run("invalid pin", func(t *testing.T) {
		w := m4AddrPatch(t, app, token, original.ID, map[string]any{"postalCode": "123"})
		env := m3ExpectError(t, w, http.StatusBadRequest, response.CodeValidationError)
		m4AddrExpectDetailFields(t, env, "postalCode")
	})

	after := m4AddrDBRowByID(t, app, original.ID)
	m4AddrExpectRowsEqual(t, "failed PATCH validation", after, before)
	got := m4AddrGetOK(t, app, token, original.ID)
	m4AddrRequireDTOEqual(t, "GET after failed PATCH validation", got, original)
}

func TestM4AddrUpdateServiceability(t *testing.T) {
	app := newM3App(t, nil)
	user, _ := m4AddrNewUser(t, app, "m4addr.update.serviceable@example.com")
	token := user.AccessToken
	original := m4AddrCreate201(t, app, token, m4AddrBaseInput())
	before := m4AddrDBRowByID(t, app, original.ID)

	cases := []struct {
		name   string
		patch  map[string]any
		status int
		code   string
		fields []string
	}{
		{
			name:   "state maharashtra",
			patch:  map[string]any{"state": "Maharashtra"},
			status: http.StatusUnprocessableEntity,
			code:   response.CodeDeliveryNotServiceable,
			fields: []string{"state"},
		},
		{
			name:   "state haryana",
			patch:  map[string]any{"state": "Haryana"},
			status: http.StatusUnprocessableEntity,
			code:   response.CodeDeliveryNotServiceable,
			fields: []string{"state"},
		},
		{
			name:   "pin 400001 with delhi state",
			patch:  map[string]any{"postalCode": "400001"},
			status: http.StatusUnprocessableEntity,
			code:   response.CodeDeliveryNotServiceable,
			fields: []string{"postalCode"},
		},
		{
			name:   "state delhi pin 400001",
			patch:  map[string]any{"state": "Delhi", "postalCode": "400001"},
			status: http.StatusUnprocessableEntity,
			code:   response.CodeDeliveryNotServiceable,
			fields: []string{"postalCode"},
		},
		{
			name:   "mumbai pin 400001",
			patch:  map[string]any{"state": "Mumbai", "postalCode": "400001"},
			status: http.StatusUnprocessableEntity,
			code:   response.CodeDeliveryNotServiceable,
			fields: []string{"state", "postalCode"},
		},
		{
			name:   "invalid pin format precedes serviceability",
			patch:  map[string]any{"state": "Maharashtra", "postalCode": "123"},
			status: http.StatusBadRequest,
			code:   response.CodeValidationError,
			fields: []string{"postalCode"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := m4AddrPatch(t, app, token, original.ID, tc.patch)
			env := m3ExpectError(t, w, tc.status, tc.code)
			m4AddrExpectDetailFields(t, env, tc.fields...)
			if env.Error.Message == "" {
				t.Errorf("error envelope has empty message")
			}
			after := m4AddrDBRowByID(t, app, original.ID)
			m4AddrExpectRowsEqual(t, "failed PATCH serviceability", after, before)
		})
	}

	got := m4AddrGetOK(t, app, token, original.ID)
	m4AddrRequireDTOEqual(t, "GET after failed serviceability PATCH", got, original)
}

func TestM4AddrUpdateNotFound(t *testing.T) {
	app := newM3App(t, nil)
	userA, userAID := m4AddrNewUser(t, app, "m4addr.update.notfound.a@example.com")
	tokenA := userA.AccessToken
	addrA := m4AddrCreate201(t, app, tokenA, m4AddrBaseInput())
	beforeA := m4AddrDBRowByID(t, app, addrA.ID)

	t.Run("unknown uuid", func(t *testing.T) {
		w := m4AddrPatch(t, app, tokenA, uuid.NewString(), map[string]any{"city": "New Delhi"})
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	})

	t.Run("malformed uuid", func(t *testing.T) {
		w := m4AddrPatch(t, app, tokenA, "not-a-uuid", map[string]any{"city": "New Delhi"})
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	})

	t.Run("foreign address", func(t *testing.T) {
		userB, _ := m4AddrNewUser(t, app, "m4addr.update.notfound.b@example.com")
		addrB := m4AddrCreate201(t, app, userB.AccessToken, m4AddrBaseInput())
		beforeB := m4AddrDBRowByID(t, app, addrB.ID)

		w := m4AddrPatch(t, app, tokenA, addrB.ID, map[string]any{"city": "Hacked", "isDefault": false})
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		afterB := m4AddrDBRowByID(t, app, addrB.ID)
		m4AddrExpectRowsEqual(t, "foreign PATCH target", afterB, beforeB)
		afterA := m4AddrDBRowByID(t, app, addrA.ID)
		m4AddrExpectRowsEqual(t, "caller address after foreign PATCH", afterA, beforeA)
		if got := m4AddrActiveCount(t, app, userAID); got != 1 {
			t.Errorf("caller active addresses = %d, want 1", got)
		}
	})
}

func TestM4AddrUpdateDefaultRules(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.update.default@example.com")
	token := user.AccessToken

	addr1 := m4AddrCreate201(t, app, token, m4AddrBaseInput())
	body2 := m4AddrBaseInput()
	body2["label"] = "Work"
	addr2 := m4AddrCreate201(t, app, token, body2)
	body3 := m4AddrBaseInput()
	body3["label"] = "Parents"
	addr3 := m4AddrCreate201(t, app, token, body3)
	if !addr1.IsDefault || addr2.IsDefault || addr3.IsDefault {
		t.Fatalf("initial defaults = %t/%t/%t, want true/false/false", addr1.IsDefault, addr2.IsDefault, addr3.IsDefault)
	}

	t.Run("setting isDefault true unsets previous default", func(t *testing.T) {
		got := m4AddrPatchOK(t, app, token, addr2.ID, map[string]any{"isDefault": true})
		if !got.IsDefault {
			t.Errorf("patched address isDefault = false, want true")
		}
		if m4AddrGetOK(t, app, token, addr1.ID).IsDefault {
			t.Errorf("previous default is still default")
		}
		if m4AddrGetOK(t, app, token, addr3.ID).IsDefault {
			t.Errorf("third address unexpectedly became default")
		}
		m4AddrExpectDefaultIs(t, app, userID, addr2.ID)
		items, count, _ := m4AddrListOK(t, app, token)
		if count != 3 || len(items) != 3 || items[0].ID != addr2.ID || !items[0].IsDefault {
			t.Errorf("list = count %d ids %v, want %s first as default", count, m4AddrListIDs(items), addr2.ID)
		}
	})

	t.Run("clearing isDefault promotes oldest other active", func(t *testing.T) {
		exclude := m4AddrMustUUID(t, addr2.ID)
		expected := m4AddrOldestActiveID(t, app, userID, &exclude)
		if expected == nil {
			t.Fatalf("no other active address found to promote")
		}
		got := m4AddrPatchOK(t, app, token, addr2.ID, map[string]any{"isDefault": false})
		if got.IsDefault {
			t.Errorf("cleared address isDefault = true, want false")
		}
		m4AddrExpectDefaultIs(t, app, userID, expected.String())
		if !m4AddrGetOK(t, app, token, expected.String()).IsDefault {
			t.Errorf("promoted address %s is not default", expected)
		}
		otherID := addr3.ID
		if expected.String() == addr3.ID {
			otherID = addr1.ID
		}
		if m4AddrGetOK(t, app, token, otherID).IsDefault {
			t.Errorf("non-promoted address %s became default", otherID)
		}
		items, count, _ := m4AddrListOK(t, app, token)
		if count != 3 || len(items) != 3 || items[0].ID != expected.String() || !items[0].IsDefault {
			t.Errorf("list = count %d ids %v, want promoted %s first", count, m4AddrListIDs(items), expected)
		}
	})

	t.Run("clearing isDefault on only address keeps default", func(t *testing.T) {
		userC, userCID := m4AddrNewUser(t, app, "m4addr.update.default.single@example.com")
		only := m4AddrCreate201(t, app, userC.AccessToken, m4AddrBaseInput())
		got := m4AddrPatchOK(t, app, userC.AccessToken, only.ID, map[string]any{"isDefault": false})
		if !got.IsDefault {
			t.Errorf("only active address isDefault = false after clearing, want true")
		}
		m4AddrExpectDefaultIs(t, app, userCID, only.ID)
	})
}

func TestM4AddrSetDefault(t *testing.T) {
	app := newM3App(t, nil)
	userA, userAID := m4AddrNewUser(t, app, "m4addr.setdefault.a@example.com")
	tokenA := userA.AccessToken

	addr1 := m4AddrCreate201(t, app, tokenA, m4AddrBaseInput())
	body2 := m4AddrBaseInput()
	body2["label"] = "Work"
	addr2 := m4AddrCreate201(t, app, tokenA, body2)
	body3 := m4AddrBaseInput()
	body3["label"] = "Parents"
	addr3 := m4AddrCreate201(t, app, tokenA, body3)

	t.Run("sets second address as sole default", func(t *testing.T) {
		got := m4AddrSetDefaultOK(t, app, tokenA, addr2.ID)
		if got.ID != addr2.ID || !got.IsDefault {
			t.Errorf("set-default response = id %s isDefault %t, want %s/true", got.ID, got.IsDefault, addr2.ID)
		}
		if m4AddrGetOK(t, app, tokenA, addr1.ID).IsDefault {
			t.Errorf("previous default is still default")
		}
		if m4AddrGetOK(t, app, tokenA, addr3.ID).IsDefault {
			t.Errorf("third address is default")
		}
		m4AddrExpectDefaultIs(t, app, userAID, addr2.ID)
		items, count, _ := m4AddrListOK(t, app, tokenA)
		if count != 3 || len(items) != 3 || items[0].ID != addr2.ID || !items[0].IsDefault {
			t.Errorf("list = count %d ids %v, want %s first", count, m4AddrListIDs(items), addr2.ID)
		}
	})

	t.Run("idempotent when already default", func(t *testing.T) {
		got := m4AddrSetDefaultOK(t, app, tokenA, addr2.ID)
		if got.ID != addr2.ID || !got.IsDefault {
			t.Errorf("idempotent set-default response = id %s isDefault %t", got.ID, got.IsDefault)
		}
		m4AddrExpectDefaultIs(t, app, userAID, addr2.ID)
		items, count, _ := m4AddrListOK(t, app, tokenA)
		if count != 3 || len(items) != 3 || items[0].ID != addr2.ID || !items[0].IsDefault {
			t.Errorf("list after idempotent set = count %d ids %v, want %s first", count, m4AddrListIDs(items), addr2.ID)
		}
	})

	t.Run("unknown malformed and foreign", func(t *testing.T) {
		w := m4AddrSetDefaultReq(t, app, tokenA, uuid.NewString())
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		w = m4AddrSetDefaultReq(t, app, tokenA, "not-a-uuid")
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		userB, userBID := m4AddrNewUser(t, app, "m4addr.setdefault.b@example.com")
		addrB := m4AddrCreate201(t, app, userB.AccessToken, m4AddrBaseInput())
		beforeB := m4AddrDBRowByID(t, app, addrB.ID)

		// User A cannot set user B's address as default (nor change B's default).
		w = m4AddrSetDefaultReq(t, app, tokenA, addrB.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
		afterB := m4AddrDBRowByID(t, app, addrB.ID)
		m4AddrExpectRowsEqual(t, "foreign set-default target", afterB, beforeB)
		m4AddrExpectDefaultIs(t, app, userBID, addrB.ID)
		m4AddrExpectDefaultIs(t, app, userAID, addr2.ID)
	})
}

func TestM4AddrSetDefaultConcurrent(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.setdefault.concurrent@example.com")
	token := user.AccessToken

	ids := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		body := m4AddrBaseInput()
		body["label"] = fmt.Sprintf("Addr %d", i+1)
		body["line1"] = fmt.Sprintf("%d Street", i+1)
		body["isDefault"] = false
		dto := m4AddrCreate201(t, app, token, body)
		ids = append(ids, dto.ID)
	}

	const workers = 12
	type result struct {
		status    int
		body      []byte
		requested string
	}
	results := make(chan result, workers)
	handler := app.server.Handler()
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		id := ids[i%len(ids)]
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			status, body := m4AddrServe(handler, http.MethodPut, "/api/v1/addresses/"+id+"/default", token, nil)
			results <- result{status: status, body: body, requested: id}
		}(id)
	}
	wg.Wait()
	close(results)

	okCount := 0
	for res := range results {
		if res.status != http.StatusOK {
			t.Errorf("concurrent set-default %s status = %d, want 200 (body=%s)", res.requested, res.status, res.body)
			continue
		}
		var env struct {
			Data m4AddrDTO `json:"data"`
		}
		if err := json.Unmarshal(res.body, &env); err != nil {
			t.Errorf("decode concurrent set-default body: %v (body=%s)", err, res.body)
			continue
		}
		if env.Data.ID != res.requested {
			t.Errorf("concurrent set-default id = %q, want %q", env.Data.ID, res.requested)
		}
		if !env.Data.IsDefault {
			t.Errorf("concurrent set-default %s response isDefault = false", res.requested)
		}
		okCount++
	}
	if okCount != workers {
		t.Errorf("successful concurrent set-default responses = %d, want %d", okCount, workers)
	}

	if got := m4AddrDefaultCount(t, app, userID); got != 1 {
		t.Fatalf("default count after concurrent set-default = %d, want 1", got)
	}
	defaultIDs := m4AddrDefaultIDs(t, app, userID)
	if len(defaultIDs) != 1 {
		t.Fatalf("default ids = %v, want exactly 1", defaultIDs)
	}
	items, count, _ := m4AddrListOK(t, app, token)
	if count != 3 || len(items) != 3 {
		t.Fatalf("list after concurrent set-default = count %d items %d, want 3/3", count, len(items))
	}
	if !items[0].IsDefault || items[0].ID != defaultIDs[0].String() {
		t.Errorf("list first = id %s isDefault %t, want DB default %s first", items[0].ID, items[0].IsDefault, defaultIDs[0])
	}
	for i := 1; i < len(items); i++ {
		if items[i].IsDefault {
			t.Errorf("list[%d] %s is also default", i, items[i].ID)
		}
	}
}

func TestM4AddrDelete(t *testing.T) {
	app := newM3App(t, nil)

	t.Run("non-default address", func(t *testing.T) {
		user, userID := m4AddrNewUser(t, app, "m4addr.delete.nondefault@example.com")
		token := user.AccessToken
		d1 := m4AddrCreate201(t, app, token, m4AddrBaseInput())
		body2 := m4AddrBaseInput()
		body2["label"] = "Work"
		d2 := m4AddrCreate201(t, app, token, body2)
		body3 := m4AddrBaseInput()
		body3["label"] = "Parents"
		d3 := m4AddrCreate201(t, app, token, body3)

		w := m4AddrDeleteReq(t, app, token, d2.ID)
		if w.Code != http.StatusNoContent {
			t.Fatalf("delete status = %d, want 204 (body=%s)", w.Code, w.Body.String())
		}
		if w.Body.Len() != 0 {
			t.Errorf("delete body = %q, want empty", w.Body.String())
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("delete Cache-Control = %q, want no-store", got)
		}
		w = m4AddrGet(t, app, token, d2.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		items, count, _ := m4AddrListOK(t, app, token)
		if count != 2 || len(items) != 2 {
			t.Fatalf("list after delete = count %d items %d, want 2/2", count, len(items))
		}
		if items[0].ID != d1.ID || items[1].ID != d3.ID || !items[0].IsDefault || items[1].IsDefault {
			t.Errorf("list after deleting non-default = %v (defaults %t/%t), want %s(default),%s", m4AddrListIDs(items), items[0].IsDefault, items[1].IsDefault, d1.ID, d3.ID)
		}
		row := m4AddrDBRowByID(t, app, d2.ID)
		if !row.DeletedAt.Valid {
			t.Errorf("deleted address deleted_at is NULL")
		}
		if row.IsDefault {
			t.Errorf("deleted address is_default = true, want false")
		}
		m4AddrExpectDefaultIs(t, app, userID, d1.ID)
		if got := m4AddrActiveCount(t, app, userID); got != 2 {
			t.Errorf("active count = %d, want 2", got)
		}
	})

	t.Run("default promotes oldest remaining", func(t *testing.T) {
		user, userID := m4AddrNewUser(t, app, "m4addr.delete.default@example.com")
		token := user.AccessToken
		x1 := m4AddrCreate201(t, app, token, m4AddrBaseInput())
		body2 := m4AddrBaseInput()
		body2["label"] = "Second"
		x2 := m4AddrCreate201(t, app, token, body2)
		body3 := m4AddrBaseInput()
		body3["label"] = "Third"
		x3 := m4AddrCreate201(t, app, token, body3)

		exclude := m4AddrMustUUID(t, x1.ID)
		expected := m4AddrOldestActiveID(t, app, userID, &exclude)
		if expected == nil {
			t.Fatalf("no remaining active address to promote")
		}

		w := m4AddrDeleteReq(t, app, token, x1.ID)
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Fatalf("delete default status=%d body=%q, want 204 empty", w.Code, w.Body.String())
		}
		w = m4AddrGet(t, app, token, x1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		row := m4AddrDBRowByID(t, app, x1.ID)
		if !row.DeletedAt.Valid || row.IsDefault {
			t.Errorf("deleted default row = deleted_at valid %t, is_default %t, want true/false", row.DeletedAt.Valid, row.IsDefault)
		}
		m4AddrExpectDefaultIs(t, app, userID, expected.String())
		if !m4AddrGetOK(t, app, token, expected.String()).IsDefault {
			t.Errorf("promoted address %s is not default", expected)
		}
		otherID := x3.ID
		if expected.String() == x3.ID {
			otherID = x2.ID
		}
		if m4AddrGetOK(t, app, token, otherID).IsDefault {
			t.Errorf("non-promoted address %s is default", otherID)
		}
		items, count, _ := m4AddrListOK(t, app, token)
		if count != 2 || len(items) != 2 || items[0].ID != expected.String() || !items[0].IsDefault {
			t.Errorf("list after deleting default = count %d ids %v, want %s first as default", count, m4AddrListIDs(items), expected)
		}

		// Soft-deleted rows behave as not found for delete and set-default.
		w = m4AddrDeleteReq(t, app, token, x1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
		w = m4AddrSetDefaultReq(t, app, token, x1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
	})

	t.Run("only default address", func(t *testing.T) {
		user, userID := m4AddrNewUser(t, app, "m4addr.delete.only@example.com")
		token := user.AccessToken
		y1 := m4AddrCreate201(t, app, token, m4AddrBaseInput())

		w := m4AddrDeleteReq(t, app, token, y1.ID)
		if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
			t.Fatalf("delete only address status=%d body=%q, want 204 empty", w.Code, w.Body.String())
		}
		w = m4AddrGet(t, app, token, y1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		items, count, raw := m4AddrListOK(t, app, token)
		if raw != "[]" || count != 0 || len(items) != 0 {
			t.Errorf("list after deleting only address = raw %q count %d items %d, want []/0/0", raw, count, len(items))
		}
		if got := m4AddrActiveCount(t, app, userID); got != 0 {
			t.Errorf("active count = %d, want 0", got)
		}
		if got := m4AddrDefaultCount(t, app, userID); got != 0 {
			t.Errorf("default count = %d, want 0", got)
		}
		row := m4AddrDBRowByID(t, app, y1.ID)
		if !row.DeletedAt.Valid || row.IsDefault {
			t.Errorf("deleted only address row = deleted_at valid %t, is_default %t, want true/false", row.DeletedAt.Valid, row.IsDefault)
		}

		y2 := m4AddrCreate201(t, app, token, m4AddrBaseInput())
		if !y2.IsDefault {
			t.Errorf("address created after deleting only address isDefault = false, want true")
		}
		m4AddrExpectDefaultIs(t, app, userID, y2.ID)
	})

	t.Run("unknown malformed and foreign", func(t *testing.T) {
		userA, userAID := m4AddrNewUser(t, app, "m4addr.delete.unknown.a@example.com")
		tokenA := userA.AccessToken
		addrA := m4AddrCreate201(t, app, tokenA, m4AddrBaseInput())
		beforeA := m4AddrDBRowByID(t, app, addrA.ID)

		userB, userBID := m4AddrNewUser(t, app, "m4addr.delete.unknown.b@example.com")
		tokenB := userB.AccessToken
		addrB := m4AddrCreate201(t, app, tokenB, m4AddrBaseInput())
		beforeB := m4AddrDBRowByID(t, app, addrB.ID)

		w := m4AddrDeleteReq(t, app, tokenA, uuid.NewString())
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		w = app.do(t, http.MethodDelete, "/api/v1/addresses/not-a-uuid", nil, withBearer(tokenA))
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		w = m4AddrDeleteReq(t, app, tokenA, addrB.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)

		afterB := m4AddrDBRowByID(t, app, addrB.ID)
		m4AddrExpectRowsEqual(t, "foreign delete target", afterB, beforeB)
		afterA := m4AddrDBRowByID(t, app, addrA.ID)
		m4AddrExpectRowsEqual(t, "caller address after foreign delete", afterA, beforeA)

		gotB := m4AddrGetOK(t, app, tokenB, addrB.ID)
		m4AddrRequireDTOEqual(t, "foreign address still readable", gotB, addrB)
		if got := m4AddrActiveCount(t, app, userAID); got != 1 {
			t.Errorf("user A active count = %d, want 1", got)
		}
		if got := m4AddrActiveCount(t, app, userBID); got != 1 {
			t.Errorf("user B active count = %d, want 1", got)
		}
		m4AddrExpectDefaultIs(t, app, userAID, addrA.ID)
		m4AddrExpectDefaultIs(t, app, userBID, addrB.ID)
	})
}

func TestM4AddrMaxFiveSequential(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.max.sequential@example.com")
	token := user.AccessToken

	ids := make([]string, 0, 5)
	for i := 0; i < 5; i++ {
		body := m4AddrMinimalInput()
		body["label"] = fmt.Sprintf("Addr %d", i+1)
		body["line1"] = fmt.Sprintf("%d Street", i+1)
		body["isDefault"] = false
		dto := m4AddrCreate201(t, app, token, body)
		wantDefault := i == 0
		if dto.IsDefault != wantDefault {
			t.Errorf("address %d isDefault = %t, want %t", i+1, dto.IsDefault, wantDefault)
		}
		ids = append(ids, dto.ID)
	}
	if got := m4AddrActiveCount(t, app, userID); got != 5 {
		t.Fatalf("active count = %d, want 5", got)
	}
	m4AddrExpectDefaultIs(t, app, userID, ids[0])

	body6 := m4AddrMinimalInput()
	body6["label"] = "Addr 6"
	w := m4AddrCreate(t, app, token, body6)
	env := m3ExpectError(t, w, http.StatusConflict, response.CodeConflict)
	if env.Error.Message == "" {
		t.Errorf("409 envelope has empty message")
	}
	if got := m4AddrActiveCount(t, app, userID); got != 5 {
		t.Errorf("active count after 6th create = %d, want 5", got)
	}
	m4AddrExpectDefaultIs(t, app, userID, ids[0])
	items, count, _ := m4AddrListOK(t, app, token)
	if count != 5 || len(items) != 5 {
		t.Errorf("list after 6th create = count %d items %d, want 5/5", count, len(items))
	}

	w = m4AddrDeleteReq(t, app, token, ids[1])
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want 204 (body=%s)", w.Code, w.Body.String())
	}
	if got := m4AddrActiveCount(t, app, userID); got != 4 {
		t.Errorf("active count after delete = %d, want 4", got)
	}
	body7 := m4AddrMinimalInput()
	body7["label"] = "Addr 7"
	dto7 := m4AddrCreate201(t, app, token, body7)
	if dto7.ID == ids[1] {
		t.Errorf("recreated address reused deleted id %s", ids[1])
	}
	if got := m4AddrActiveCount(t, app, userID); got != 5 {
		t.Errorf("active count after recreate = %d, want 5", got)
	}
	m4AddrExpectDefaultIs(t, app, userID, ids[0])
	items, count, _ = m4AddrListOK(t, app, token)
	wantIDs := []string{ids[0], ids[2], ids[3], ids[4], dto7.ID}
	if count != 5 || len(items) != 5 || !m4AddrStringIDsEqual(m4AddrListIDs(items), wantIDs) {
		t.Errorf("list after recreate = count %d ids %v, want set %v", count, m4AddrListIDs(items), wantIDs)
	}
}

func TestM4AddrMaxFiveConcurrentCreates(t *testing.T) {
	app := newM3App(t, nil)
	user, userID := m4AddrNewUser(t, app, "m4addr.max.concurrent@example.com")
	token := user.AccessToken

	const workers = 8
	raws := make([][]byte, workers)
	for i := 0; i < workers; i++ {
		body := m4AddrMinimalInput()
		body["label"] = fmt.Sprintf("Concurrent %d", i+1)
		body["line1"] = fmt.Sprintf("%d Concurrent Street", i+1)
		body["isDefault"] = false
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal concurrent create %d: %v", i, err)
		}
		raws[i] = raw
	}

	type result struct {
		status int
		body   []byte
	}
	results := make(chan result, workers)
	handler := app.server.Handler()
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(raw []byte) {
			defer wg.Done()
			status, body := m4AddrServe(handler, http.MethodPost, "/api/v1/addresses", token, raw)
			results <- result{status: status, body: body}
		}(raws[i])
	}
	wg.Wait()
	close(results)

	created := make(map[string]bool)
	conflicts := 0
	defaultResponses := 0
	defaultID := ""
	for res := range results {
		switch res.status {
		case http.StatusCreated:
			var env struct {
				Data m4AddrDTO `json:"data"`
			}
			if err := json.Unmarshal(res.body, &env); err != nil {
				t.Errorf("decode concurrent create 201 body: %v (body=%s)", err, res.body)
				continue
			}
			if _, err := uuid.Parse(env.Data.ID); err != nil {
				t.Errorf("concurrent create id %q is not a UUID: %v", env.Data.ID, err)
			}
			if env.Data.Phone != m4AddrPhone {
				t.Errorf("concurrent create phone = %q, want %q", env.Data.Phone, m4AddrPhone)
			}
			if created[env.Data.ID] {
				t.Errorf("duplicate created address id %s", env.Data.ID)
			}
			created[env.Data.ID] = true
			if env.Data.IsDefault {
				defaultResponses++
				defaultID = env.Data.ID
			}
		case http.StatusConflict:
			conflicts++
			var env response.ErrorResponse
			if err := json.Unmarshal(res.body, &env); err != nil {
				t.Errorf("decode concurrent create 409 body: %v (body=%s)", err, res.body)
				continue
			}
			if env.Error.Code != response.CodeConflict {
				t.Errorf("409 error code = %q, want %q", env.Error.Code, response.CodeConflict)
			}
		default:
			t.Errorf("unexpected concurrent create status = %d (body=%s)", res.status, res.body)
		}
	}

	if len(created) != 5 {
		t.Errorf("created addresses = %d, want 5", len(created))
	}
	if conflicts != workers-5 {
		t.Errorf("conflict responses = %d, want %d", conflicts, workers-5)
	}
	if defaultResponses != 1 {
		t.Errorf("201 responses with isDefault = true: %d, want 1", defaultResponses)
	}
	if got := m4AddrActiveCount(t, app, userID); got != 5 {
		t.Errorf("active count after concurrent creates = %d, want 5", got)
	}
	if got := m4AddrDefaultCount(t, app, userID); got != 1 {
		t.Errorf("default count after concurrent creates = %d, want 1", got)
	}
	if defaultID == "" {
		t.Fatalf("no 201 response reported isDefault = true")
	}
	m4AddrExpectDefaultIs(t, app, userID, defaultID)

	items, count, _ := m4AddrListOK(t, app, token)
	if count != 5 || len(items) != 5 {
		t.Fatalf("list after concurrent creates = count %d items %d, want 5/5", count, len(items))
	}
	if !items[0].IsDefault || items[0].ID != defaultID {
		t.Errorf("list first = id %s isDefault %t, want DB default %s first", items[0].ID, items[0].IsDefault, defaultID)
	}
	listIDs := m4AddrListIDs(items)
	createdIDs := make([]string, 0, len(created))
	for id := range created {
		createdIDs = append(createdIDs, id)
	}
	if !m4AddrStringIDsEqual(listIDs, createdIDs) {
		t.Errorf("list ids = %v, want created ids %v", listIDs, createdIDs)
	}
}

func TestM4AddrOwnershipIsolation(t *testing.T) {
	app := newM3App(t, nil)
	userA, userAID := m4AddrNewUser(t, app, "m4addr.ownership.a@example.com")
	tokenA := userA.AccessToken
	userB, userBID := m4AddrNewUser(t, app, "m4addr.ownership.b@example.com")
	tokenB := userB.AccessToken

	addrA1 := m4AddrCreate201(t, app, tokenA, m4AddrBaseInput())
	bodyA2 := m4AddrBaseInput()
	bodyA2["label"] = "A Work"
	bodyA2["line1"] = "22 A Street"
	addrA2 := m4AddrCreate201(t, app, tokenA, bodyA2)
	beforeA1 := m4AddrDBRowByID(t, app, addrA1.ID)
	beforeA2 := m4AddrDBRowByID(t, app, addrA2.ID)

	addrB := m4AddrCreate201(t, app, tokenB, m4AddrBaseInput())
	beforeB := m4AddrDBRowByID(t, app, addrB.ID)

	t.Run("user B cannot get user A address", func(t *testing.T) {
		w := m4AddrGet(t, app, tokenB, addrA1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
		m4AddrExpectRowsEqual(t, "A1 after foreign GET", m4AddrDBRowByID(t, app, addrA1.ID), beforeA1)
	})

	t.Run("user B cannot patch user A address", func(t *testing.T) {
		w := m4AddrPatch(t, app, tokenB, addrA1.ID, map[string]any{"recipientName": "Intruder", "isDefault": false})
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
		m4AddrExpectRowsEqual(t, "A1 after foreign PATCH", m4AddrDBRowByID(t, app, addrA1.ID), beforeA1)
	})

	t.Run("user B cannot delete user A address", func(t *testing.T) {
		w := m4AddrDeleteReq(t, app, tokenB, addrA1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
		m4AddrExpectRowsEqual(t, "A1 after foreign DELETE", m4AddrDBRowByID(t, app, addrA1.ID), beforeA1)
	})

	t.Run("user B cannot set user A address default", func(t *testing.T) {
		w := m4AddrSetDefaultReq(t, app, tokenB, addrA1.ID)
		m3ExpectError(t, w, http.StatusNotFound, response.CodeNotFound)
		m4AddrExpectRowsEqual(t, "A1 after foreign set-default", m4AddrDBRowByID(t, app, addrA1.ID), beforeA1)
	})

	m4AddrExpectRowsEqual(t, "A1 final", m4AddrDBRowByID(t, app, addrA1.ID), beforeA1)
	m4AddrExpectRowsEqual(t, "A2 final", m4AddrDBRowByID(t, app, addrA2.ID), beforeA2)
	m4AddrExpectRowsEqual(t, "B final", m4AddrDBRowByID(t, app, addrB.ID), beforeB)
	m4AddrExpectDefaultIs(t, app, userAID, addrA1.ID)
	m4AddrExpectDefaultIs(t, app, userBID, addrB.ID)

	gotA := m4AddrGetOK(t, app, tokenA, addrA1.ID)
	m4AddrRequireDTOEqual(t, "user A address after foreign attempts", gotA, addrA1)

	itemsA, countA, _ := m4AddrListOK(t, app, tokenA)
	if countA != 2 || len(itemsA) != 2 {
		t.Errorf("user A list = count %d items %d, want 2/2", countA, len(itemsA))
	}
	for _, id := range m4AddrListIDs(itemsA) {
		if id == addrB.ID {
			t.Errorf("user A list leaked user B address %s", addrB.ID)
		}
	}
	itemsB, countB, _ := m4AddrListOK(t, app, tokenB)
	if countB != 1 || len(itemsB) != 1 || itemsB[0].ID != addrB.ID {
		t.Errorf("user B list = count %d ids %v, want only %s", countB, m4AddrListIDs(itemsB), addrB.ID)
	}
}
