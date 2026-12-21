package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
)

const (
	m10AdminBase     = "/api/v1/admin"
	m10DashboardPath = m10AdminBase + "/dashboard/stats"
	m10OrdersPath    = m10AdminBase + "/orders"
	m10AuditLogsPath = m10AdminBase + "/audit-logs"
	m10UsersPath     = m10AdminBase + "/users"
	m10AdminPayments = m10AdminBase + "/payments"
	m10AdminRefunds  = m10AdminBase + "/refunds"
)

type m10TopProduct struct {
	ProductID    *string `json:"productId"`
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	Quantity     int     `json:"quantity"`
	RevenuePaise int64   `json:"revenuePaise"`
}

type m10Dashboard struct {
	Range                  string          `json:"range"`
	OrdersCount            int             `json:"ordersCount"`
	RevenuePaise           int64           `json:"revenuePaise"`
	AverageOrderValuePaise int64           `json:"averageOrderValuePaise"`
	StatusCounts           map[string]int  `json:"statusCounts"`
	PaymentStatusCounts    map[string]int  `json:"paymentStatusCounts"`
	TopProducts            []m10TopProduct `json:"topProducts"`
	NewContactMessages     int             `json:"newContactMessages"`
}

type m10Customer struct {
	ID       string  `json:"id"`
	FullName string  `json:"fullName"`
	Email    string  `json:"email"`
	Phone    *string `json:"phone"`
}

type m10AdminOrderSummary struct {
	m7OrderSummary
	Customer m10Customer `json:"customer"`
}

type m10AdminOrderDetail struct {
	m7Order
	Customer m10Customer `json:"customer"`
	Payments []m7Payment `json:"payments"`
}

type m10AdminUser struct {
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
	IsBlocked            bool    `json:"isBlocked"`
	OrderCount           int     `json:"orderCount"`
	LifetimeValuePaise   int64   `json:"lifetimeValuePaise"`
}

type m10AdminUserDetail struct {
	m10AdminUser
	AddressesCount int              `json:"addressesCount"`
	RecentOrders   []m7OrderSummary `json:"recentOrders"`
}

type m10AuditLog struct {
	ID          string         `json:"id"`
	ActorUserID *string        `json:"actorUserId"`
	Action      string         `json:"action"`
	EntityType  *string        `json:"entityType"`
	EntityID    *string        `json:"entityId"`
	Metadata    map[string]any `json:"metadata"`
	IP          *string        `json:"ip"`
	CreatedAt   string         `json:"createdAt"`
}

func m10Do(t *testing.T, app *m3App, method, path, token string, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, method, path, token, body, opts...)
}

func m10DecodeData[T any](t *testing.T, label string, w *httptest.ResponseRecorder, wantStatus int) T {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("%s: status = %d, want %d (body=%q)", label, w.Code, wantStatus, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	var env struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s: decode envelope: %v (body=%q)", label, err, w.Body.String())
	}
	return env.Data
}

func m10DecodeList[T any](t *testing.T, label string, w *httptest.ResponseRecorder) ([]T, m7PageMeta) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	var env struct {
		Data []T        `json:"data"`
		Meta m7PageMeta `json:"meta"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s: decode list envelope: %v (body=%q)", label, err, w.Body.String())
	}
	if env.Data == nil {
		t.Fatalf("%s: data array is null/missing (body=%q)", label, w.Body.String())
	}
	return env.Data, env.Meta
}

func m10DashboardGet(t *testing.T, app *m3App, token, rawQuery string) *httptest.ResponseRecorder {
	t.Helper()
	path := m10DashboardPath
	if rawQuery != "" {
		path += "?" + rawQuery
	}
	return m10Do(t, app, http.MethodGet, path, token, nil)
}

func m10OrdersGet(t *testing.T, app *m3App, token string, query urlValues) *httptest.ResponseRecorder {
	t.Helper()
	return m10Do(t, app, http.MethodGet, m8PathWithQuery(m10OrdersPath, query), token, nil)
}

func m10OrderDetailGet(t *testing.T, app *m3App, token, id string) *httptest.ResponseRecorder {
	t.Helper()
	return m10Do(t, app, http.MethodGet, m10OrdersPath+"/"+id, token, nil)
}

func m10OrderStatusDo(t *testing.T, app *m3App, token, id string, body any, opts ...m3Opt) *httptest.ResponseRecorder {
	t.Helper()
	return m10Do(t, app, http.MethodPatch, m10OrdersPath+"/"+id+"/status", token, body, opts...)
}

func m10AuditLogsGet(t *testing.T, app *m3App, token string, query urlValues) *httptest.ResponseRecorder {
	t.Helper()
	return m10Do(t, app, http.MethodGet, m8PathWithQuery(m10AuditLogsPath, query), token, nil)
}

func m10UsersGet(t *testing.T, app *m3App, token string, query urlValues) *httptest.ResponseRecorder {
	t.Helper()
	return m10Do(t, app, http.MethodGet, m8PathWithQuery(m10UsersPath, query), token, nil)
}

func m10UserDetailGet(t *testing.T, app *m3App, token, id string) *httptest.ResponseRecorder {
	t.Helper()
	return m10Do(t, app, http.MethodGet, m10UsersPath+"/"+id, token, nil)
}

func m10UserPatch(t *testing.T, app *m3App, token, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return m10Do(t, app, http.MethodPatch, m10UsersPath+"/"+id, token, body)
}

func m10SetOrderPlacedAt(t *testing.T, app *m3App, orderID string, at time.Time) {
	t.Helper()
	id := m8ParseUUID(t, "set placed_at order id", orderID)
	m7Exec(t, app, `UPDATE orders SET placed_at = $2 WHERE id = $1`, id, at.UTC())
}

func m10SetOrderStatusRaw(t *testing.T, app *m3App, orderID string, status string) {
	t.Helper()
	id := m8ParseUUID(t, "set status order id", orderID)
	m7Exec(t, app, `UPDATE orders SET status = $2 WHERE id = $1`, id, status)
}

func m10SetOrderPaymentStatusRaw(t *testing.T, app *m3App, orderID string, status string) {
	t.Helper()
	id := m8ParseUUID(t, "set payment status order id", orderID)
	m7Exec(t, app, `UPDATE orders SET payment_status = $2 WHERE id = $1`, id, status)
}

func m10InsertContactMessage(t *testing.T, app *m3App, status string) uuid.UUID {
	t.Helper()
	id := newUUID(t)
	m7Exec(t, app, `
		INSERT INTO contact_messages (id, name, email, subject, message, status)
		VALUES ($1, 'Inbox Tester', 'inbox@example.com', 'General enquiry', 'Hello there', $2)`,
		id, status)
	return id
}

func m10AuditIPs(t *testing.T, app *m3App, action string) []*netip.Addr {
	t.Helper()
	rows, err := app.pool.Query(context.Background(), `
		SELECT ip FROM audit_logs WHERE action = $1 ORDER BY created_at ASC, id ASC`, action)
	if err != nil {
		t.Fatalf("query audit ips: %v", err)
	}
	defer rows.Close()
	var out []*netip.Addr
	for rows.Next() {
		var ip *netip.Addr
		if err := rows.Scan(&ip); err != nil {
			t.Fatalf("scan audit ip: %v", err)
		}
		out = append(out, ip)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate audit ips: %v", err)
	}
	return out
}

func m10ActiveRefreshTokens(t *testing.T, app *m3App, userID uuid.UUID) int {
	t.Helper()
	return int(queryInt(t, app.pool, `SELECT COUNT(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, userID))
}

func m10ISTDay(t *testing.T, now time.Time, offsetDays int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("load Asia/Kolkata: %v", err)
	}
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 12, 0, 0, 0, loc).AddDate(0, 0, offsetDays)
}

func m10ContainsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
