package tests

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func TestM10AdminRBACAllRoutes(t *testing.T) {
	app := m8NewApp(t)
	_, customerToken := m7NewUser(t, app, "m10-rbac-customer@example.com")

	orderID := uuid.NewString()
	userID := uuid.NewString()
	routes := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"dashboard", http.MethodGet, m10DashboardPath, nil},
		{"orders list", http.MethodGet, m10OrdersPath, nil},
		{"order detail", http.MethodGet, m10OrdersPath + "/" + orderID, nil},
		{"order status", http.MethodPatch, m10OrdersPath + "/" + orderID + "/status", map[string]any{"status": "confirmed"}},
		{"audit logs", http.MethodGet, m10AuditLogsPath, nil},
		{"users list", http.MethodGet, m10UsersPath, nil},
		{"user detail", http.MethodGet, m10UsersPath + "/" + userID, nil},
		{"user patch", http.MethodPatch, m10UsersPath + "/" + userID, map[string]any{"isBlocked": true}},
		// M8 finance views stay under the admin group (T10.7).
		{"admin payments", http.MethodGet, m10AdminPayments, nil},
		{"admin refunds", http.MethodGet, m10AdminRefunds, nil},
		{"admin refund create", http.MethodPost, m10OrdersPath + "/" + orderID + "/refunds", map[string]any{}},
		{"admin payment status", http.MethodPatch, m10OrdersPath + "/" + orderID + "/payment-status", map[string]any{"paymentStatus": "paid", "note": "fix"}},
	}
	callers := []struct {
		name    string
		opts    []m3Opt
		status  int
		code    string
		message string
	}{
		{"anonymous", nil, http.StatusUnauthorized, response.CodeUnauthenticated, "missing or invalid authorization header"},
		{"invalid token", []m3Opt{withBearer("not-a-jwt")}, http.StatusUnauthorized, response.CodeUnauthenticated, "invalid or expired access token"},
		{"customer", []m3Opt{withBearer(customerToken)}, http.StatusForbidden, response.CodeForbidden, "insufficient permissions"},
	}
	for _, route := range routes {
		for _, caller := range callers {
			w := m10Do(t, app, route.method, route.path, "", route.body, caller.opts...)
			m7ExpectError(t, route.name+" "+caller.name, w, caller.status, caller.code, caller.message)
		}
	}

	if got := tableCount(t, app.pool, "audit_logs"); got != 0 {
		t.Errorf("audit rows after rejected requests = %d, want 0", got)
	}
}

func TestM10AuditWriterCapturesIPMetadataAndFilters(t *testing.T) {
	app := m8NewApp(t)
	_, customerToken := m7NewUser(t, app, "m10-audit-customer@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	order, _, _ := m8PaidOrder(t, app, customerToken)
	w := m10OrderStatusDo(t, app, adminToken, order.ID, map[string]any{
		"status": "confirmed",
		"note":   "  packed with care  ",
	}, withRemoteIP("203.0.113.9"))
	updated := m10DecodeData[m7Order](t, "admin status confirm", w, http.StatusOK)
	m6AssertString(t, "status after confirm", updated.Status, "confirmed")
	if updated.ConfirmedAt == nil {
		t.Fatalf("confirmedAt is null after confirm")
	}

	ips := m10AuditIPs(t, app, "order.status.update")
	if len(ips) != 1 || ips[0] == nil || *ips[0] != netip.MustParseAddr("203.0.113.9") {
		t.Fatalf("audit IPs = %v, want [203.0.113.9]", ips)
	}

	today := time.Now().In(kolkataForTest(t)).Format("2006-01-02")
	items, meta := m10DecodeList[m10AuditLog](t, "audit logs default", m10AuditLogsGet(t, app, adminToken, nil))
	if len(items) != 1 || meta.Total != 1 || meta.Page != 1 || meta.Limit != 20 || meta.TotalPages != 1 {
		t.Fatalf("audit default list = %+v meta=%+v, want one row", items, meta)
	}
	item := items[0]
	if item.Action != "order.status.update" {
		t.Errorf("audit action = %q, want order.status.update", item.Action)
	}
	if item.ActorUserID == nil || *item.ActorUserID != adminID.String() {
		t.Errorf("audit actor = %v, want %s", item.ActorUserID, adminID)
	}
	if item.EntityType == nil || *item.EntityType != "order" || item.EntityID == nil || *item.EntityID != order.ID {
		t.Errorf("audit entity = %v/%v, want order/%s", item.EntityType, item.EntityID, order.ID)
	}
	if item.IP == nil || *item.IP != "203.0.113.9" {
		t.Errorf("audit ip = %v, want 203.0.113.9", item.IP)
	}
	if item.Metadata["from"] != "placed" || item.Metadata["to"] != "confirmed" || item.Metadata["note"] != "packed with care" {
		t.Errorf("audit metadata = %v, want from/to/note", item.Metadata)
	}
	m8AssertRFC3339Z(t, "audit createdAt", item.CreatedAt)

	filters := []urlValues{
		{"actorUserId": adminID.String()},
		{"action": "order.status.update"},
		{"entityType": "order"},
		{"from": today, "to": today},
	}
	for _, query := range filters {
		got, _ := m10DecodeList[m10AuditLog](t, "audit filter", m10AuditLogsGet(t, app, adminToken, query))
		if len(got) != 1 {
			t.Errorf("audit filter %v returned %d rows, want 1", query, len(got))
		}
	}
	for _, query := range []urlValues{
		{"actorUserId": uuid.NewString()},
		{"action": "order.refund"},
		{"entityType": "user"},
	} {
		got, meta := m10DecodeList[m10AuditLog](t, "audit miss filter", m10AuditLogsGet(t, app, adminToken, query))
		if len(got) != 0 || meta.Total != 0 || meta.TotalPages != 0 {
			t.Errorf("audit miss filter %v = %d rows meta=%+v, want 0", query, len(got), meta)
		}
	}
}

func TestM10AuditLogListOrderingPaginationAndISTDates(t *testing.T) {
	app := m8NewApp(t)
	userID, _ := m7NewUser(t, app, "m10-audit-actor@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	// Three rows around IST midnight boundaries:
	// 2026-01-10 18:29Z = 2026-01-10 23:59 IST
	// 2026-01-10 18:30Z = 2026-01-11 00:00 IST
	// 2026-01-11 18:29Z = 2026-01-11 23:59 IST
	rowIDs := []uuid.UUID{newUUID(t), newUUID(t), newUUID(t)}
	times := []time.Time{
		time.Date(2026, 1, 10, 18, 29, 0, 0, time.UTC),
		time.Date(2026, 1, 10, 18, 30, 0, 0, time.UTC),
		time.Date(2026, 1, 11, 18, 29, 0, 0, time.UTC),
	}
	m7Exec(t, app, `
		INSERT INTO audit_logs (id, actor_user_id, action, entity_type, entity_id, metadata, created_at)
		VALUES ($1, $2, 'order.status.update', 'order', 'legacy-1', '{"from":"placed","to":"confirmed"}', $3)`,
		rowIDs[0], adminID, times[0])
	m7Exec(t, app, `
		INSERT INTO audit_logs (id, actor_user_id, action, entity_type, entity_id, metadata, created_at)
		VALUES ($1, $2, 'contact.status.update', 'contact_message', 'msg-1', '{"from":"new","to":"read"}', $3)`,
		rowIDs[1], adminID, times[1])
	m7Exec(t, app, `
		INSERT INTO audit_logs (id, actor_user_id, action, entity_type, entity_id, metadata, created_at)
		VALUES ($1, $2, 'user.update', 'user', 'user-1', '{"role":{"from":"customer","to":"admin"}}', $3)`,
		rowIDs[2], userID, times[2])

	// Soft-deleting the actor retains the actor UUID on the audit row.
	m7Exec(t, app, `UPDATE users SET deleted_at = now() WHERE id = $1`, userID)

	items, meta := m10DecodeList[m10AuditLog](t, "audit order", m10AuditLogsGet(t, app, adminToken, nil))
	if len(items) != 3 || meta.Total != 3 || meta.Page != 1 || meta.Limit != 20 || meta.TotalPages != 1 {
		t.Fatalf("audit list = %d rows meta=%+v, want 3 rows", len(items), meta)
	}
	for i, want := range []uuid.UUID{rowIDs[2], rowIDs[1], rowIDs[0]} {
		if items[i].ID != want.String() {
			t.Errorf("audit[%d].id = %s, want %s (newest first)", i, items[i].ID, want)
		}
	}
	if items[0].ActorUserID == nil || *items[0].ActorUserID != userID.String() {
		t.Errorf("deleted actor not represented by UUID: got %v, want %s", items[0].ActorUserID, userID)
	}
	if items[0].Metadata["role"] == nil {
		t.Errorf("metadata missing role for row %s: %v", items[0].ID, items[0].Metadata)
	}

	// Pagination limit=2 page=1/2.
	page1, page1Meta := m10DecodeList[m10AuditLog](t, "audit page 1", m10AuditLogsGet(t, app, adminToken, urlValues{"limit": "2", "page": "1"}))
	if len(page1) != 2 || page1Meta.Total != 3 || page1Meta.TotalPages != 2 || page1Meta.Limit != 2 || page1Meta.Page != 1 {
		t.Fatalf("audit page1 = %d meta=%+v", len(page1), page1Meta)
	}
	page2, page2Meta := m10DecodeList[m10AuditLog](t, "audit page 2", m10AuditLogsGet(t, app, adminToken, urlValues{"limit": "2", "page": "2"}))
	if len(page2) != 1 || page2Meta.Total != 3 || page2Meta.TotalPages != 2 || page2Meta.Page != 2 {
		t.Fatalf("audit page2 = %d meta=%+v", len(page2), page2Meta)
	}
	if page1[0].ID != rowIDs[2].String() || page1[1].ID != rowIDs[1].String() || page2[0].ID != rowIDs[0].String() {
		t.Errorf("audit pagination order = %s,%s / %s", page1[0].ID, page1[1].ID, page2[0].ID)
	}

	// Inclusive IST day boundaries: Jan 11 includes 00:00 and 23:59 IST rows.
	dayItems, dayMeta := m10DecodeList[m10AuditLog](t, "audit IST day", m10AuditLogsGet(t, app, adminToken, urlValues{"from": "2026-01-11", "to": "2026-01-11"}))
	if len(dayItems) != 2 || dayMeta.Total != 2 {
		t.Fatalf("audit 2026-01-11 IST = %d rows, want 2", len(dayItems))
	}
	if dayItems[0].ID != rowIDs[2].String() || dayItems[1].ID != rowIDs[1].String() {
		t.Errorf("audit IST day rows = %s,%s, want %s,%s", dayItems[0].ID, dayItems[1].ID, rowIDs[2], rowIDs[1])
	}
	fromItems, _ := m10DecodeList[m10AuditLog](t, "audit from only", m10AuditLogsGet(t, app, adminToken, urlValues{"from": "2026-01-11"}))
	if len(fromItems) != 2 {
		t.Errorf("audit from=2026-01-11 = %d rows, want 2", len(fromItems))
	}
	toItems, _ := m10DecodeList[m10AuditLog](t, "audit to only", m10AuditLogsGet(t, app, adminToken, urlValues{"to": "2026-01-10"}))
	if len(toItems) != 1 || toItems[0].ID != rowIDs[0].String() {
		t.Errorf("audit to=2026-01-10 = %+v, want only first row", toItems)
	}

	// Entity type + action filters.
	actionItems, _ := m10DecodeList[m10AuditLog](t, "audit action filter", m10AuditLogsGet(t, app, adminToken, urlValues{"action": "user.update"}))
	if len(actionItems) != 1 || actionItems[0].ID != rowIDs[2].String() {
		t.Errorf("audit action=user.update = %+v, want row 3", actionItems)
	}
	entityItems, _ := m10DecodeList[m10AuditLog](t, "audit entity filter", m10AuditLogsGet(t, app, adminToken, urlValues{"entityType": "order"}))
	if len(entityItems) != 1 || entityItems[0].ID != rowIDs[0].String() {
		t.Errorf("audit entityType=order = %+v, want row 1", entityItems)
	}

	// Validation errors.
	for _, tc := range []struct {
		name  string
		query urlValues
		want  string
	}{
		{"bad actor", urlValues{"actorUserId": "nope"}, "actorUserId|must be a valid UUID"},
		{"long action", urlValues{"action": strings.Repeat("a", 121)}, "action|must be at most 120 characters"},
		{"long entity", urlValues{"entityType": strings.Repeat("e", 61)}, "entityType|must be at most 60 characters"},
		{"bad from", urlValues{"from": "2026-1-1"}, "from|must be a date (YYYY-MM-DD)"},
		{"bad to", urlValues{"to": "2026-13-01"}, "to|must be a date (YYYY-MM-DD)"},
		{"from after to", urlValues{"from": "2026-01-12", "to": "2026-01-11"}, "from|must not be after to"},
		{"bad page", urlValues{"page": "0"}, "page|must be at least 1"},
		{"bad limit", urlValues{"limit": "101"}, "limit|must be between 1 and 100"},
	} {
		w := m10AuditLogsGet(t, app, adminToken, tc.query)
		m7ExpectValidationError(t, "audit "+tc.name, w, tc.want)
	}
}

func kolkataForTest(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("load Asia/Kolkata: %v", err)
	}
	return loc
}
