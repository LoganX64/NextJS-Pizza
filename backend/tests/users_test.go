package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/admin"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func m10FindAuditRow(rows []m8AuditRow, key string, want any) *m8AuditRow {
	for i := range rows {
		if reflect.DeepEqual(rows[i].Metadata[key], want) {
			return &rows[i]
		}
	}
	return nil
}

func TestM10AdminUsersListAggregatesFiltersAndDetail(t *testing.T) {
	app := m8NewApp(t)
	aliceID, aliceToken := m7NewUser(t, app, "m10-users-alice@example.com")
	bobID, _ := m7NewUser(t, app, "m10-users-bob@example.com")
	carolID, _ := m7NewUser(t, app, "m10-users-carol@example.com")
	danaID, _ := m7NewUser(t, app, "m10-users-dana@example.com")
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	m7Exec(t, app, `UPDATE users SET full_name = 'Alice Kulkarni', phone = '9876501234' WHERE id = $1`, aliceID)
	m7Exec(t, app, `UPDATE users SET full_name = 'Bob Verma', phone = NULL WHERE id = $1`, bobID)
	m7Exec(t, app, `UPDATE users SET full_name = 'Carol Nair', phone = '9123456780' WHERE id = $1`, carolID)
	m7Exec(t, app, `UPDATE users SET full_name = 'Dana Deleted', phone = '9000000000' WHERE id = $1`, danaID)
	m7Exec(t, app, `UPDATE users SET role = 'admin' WHERE id = $1`, bobID)
	m7Exec(t, app, `UPDATE users SET is_blocked = true WHERE id = $1`, carolID)
	m7Exec(t, app, `UPDATE users SET deleted_at = now() WHERE id = $1`, danaID)

	// Alice's orders: A1..A6 paid, one partial refund, one raw-cancelled, one
	// pending_payment. Paid orderCount includes cancelled; lifetime value
	// excludes cancelled and subtracts processed refunds on non-cancelled orders.
	orders := make([]m7Order, 6)
	for i := range orders {
		order, _, _ := m8PaidOrder(t, app, aliceToken)
		orders[i] = order
		m10SetOrderPlacedAt(t, app, order.ID, time.Date(2026, 1, i+1, 6, 0, 0, 0, time.UTC))
	}
	A1, A2, A3, A4, A5, A6 := orders[0], orders[1], orders[2], orders[3], orders[4], orders[5]
	m8AdminRefundOK(t, app, adminToken, A2.ID, map[string]any{"amountPaise": 100})
	m10SetOrderStatusRaw(t, app, A3.ID, "cancelled")
	pending, _, _ := m7CheckoutOK(t, app, aliceToken, m7BaseCheckoutBody())
	if pending.Order.Status != "pending_payment" {
		t.Fatalf("pending order status = %q", pending.Order.Status)
	}

	// Addresses: two active + one soft-deleted.
	m7Exec(t, app, `INSERT INTO addresses (id, user_id, label, recipient_name, phone, line1, city, state, postal_code, is_default)
		VALUES ($1, $2, 'Home', 'Alice', '9876501234', '1 Street', 'New Delhi', 'Delhi', '110001', true)`, newUUID(t), aliceID)
	m7Exec(t, app, `INSERT INTO addresses (id, user_id, label, recipient_name, phone, line1, city, state, postal_code, is_default)
		VALUES ($1, $2, 'Work', 'Alice', '9876501234', '2 Street', 'New Delhi', 'Delhi', '110002', false)`, newUUID(t), aliceID)
	m7Exec(t, app, `INSERT INTO addresses (id, user_id, label, recipient_name, phone, line1, city, state, postal_code, is_default, deleted_at)
		VALUES ($1, $2, 'Old', 'Alice', '9876501234', '3 Street', 'New Delhi', 'Delhi', '110003', false, now())`, newUUID(t), aliceID)

	wantLifetime := A1.TotalPaise + A2.TotalPaise - 100 + A4.TotalPaise + A5.TotalPaise + A6.TotalPaise

	// Default list: all non-deleted accounts, newest first; deleted Dana absent.
	items, meta := m10DecodeList[m10AdminUser](t, "admin users default", m10UsersGet(t, app, adminToken, nil))
	if len(items) != 4 || meta.Page != 1 || meta.Limit != 20 || meta.Total != 4 || meta.TotalPages != 1 {
		t.Fatalf("admin users default = %d items meta=%+v, want 4", len(items), meta)
	}
	wantOrder := []uuid.UUID{carolID, bobID, aliceID, adminID}
	for i, want := range wantOrder {
		if items[i].ID != want.String() {
			t.Errorf("admin users[%d].id = %s, want %s", i, items[i].ID, want)
		}
	}
	alice := items[2]
	if alice.FullName != "Alice Kulkarni" || alice.Email != "m10-users-alice@example.com" ||
		alice.Phone == nil || *alice.Phone != "9876501234" || alice.Role != "customer" ||
		!alice.EmailVerified || alice.IsBlocked {
		t.Errorf("alice admin user = %+v", alice)
	}
	if alice.OrderCount != 6 || alice.LifetimeValuePaise != wantLifetime {
		t.Errorf("alice aggregates = count %d value %d, want 6/%d", alice.OrderCount, alice.LifetimeValuePaise, wantLifetime)
	}
	bob := items[1]
	if bob.Role != "admin" || bob.Phone != nil || bob.OrderCount != 0 || bob.LifetimeValuePaise != 0 {
		t.Errorf("bob admin user = %+v", bob)
	}
	carol := items[0]
	if !carol.IsBlocked || carol.Role != "customer" || carol.FullName != "Carol Nair" {
		t.Errorf("carol admin user = %+v", carol)
	}
	if seedAdmin := items[3]; seedAdmin.Role != "admin" || seedAdmin.IsBlocked {
		t.Errorf("seed admin = %+v", seedAdmin)
	}

	// Role and blocked filters.
	for _, tc := range []struct {
		label string
		query urlValues
		want  []uuid.UUID
	}{
		{"role customer", urlValues{"role": "customer"}, []uuid.UUID{carolID, aliceID}},
		{"role admin", urlValues{"role": "admin"}, []uuid.UUID{bobID, adminID}},
		{"blocked true", urlValues{"isBlocked": "true"}, []uuid.UUID{carolID}},
		{"blocked false", urlValues{"isBlocked": "false"}, []uuid.UUID{bobID, aliceID, adminID}},
		{"blocked TRUE case", urlValues{"isBlocked": "TRUE"}, []uuid.UUID{carolID}},
		{"customer + blocked", urlValues{"role": "customer", "isBlocked": "true"}, []uuid.UUID{carolID}},
	} {
		got, gotMeta := m10DecodeList[m10AdminUser](t, "admin users "+tc.label, m10UsersGet(t, app, adminToken, tc.query))
		if int(gotMeta.Total) != len(tc.want) || len(got) != len(tc.want) {
			t.Errorf("admin users %s = %d items total=%d, want %d", tc.label, len(got), gotMeta.Total, len(tc.want))
			continue
		}
		for i, want := range tc.want {
			if got[i].ID != want.String() {
				t.Errorf("admin users %s[%d] = %s, want %s", tc.label, i, got[i].ID, want)
			}
		}
	}

	// Search q over name, email, phone; deleted users never match.
	for _, tc := range []struct {
		label string
		q     urlValues
		want  []uuid.UUID
	}{
		{"name", urlValues{"q": "  alice "}, []uuid.UUID{aliceID}},
		{"last name uppercase", urlValues{"q": "KULKARNI"}, []uuid.UUID{aliceID}},
		{"email", urlValues{"q": "m10-users-bob@"}, []uuid.UUID{bobID}},
		{"phone", urlValues{"q": "912345"}, []uuid.UUID{carolID}},
		{"deleted excluded", urlValues{"q": "dana"}, []uuid.UUID{}},
		{"no match", urlValues{"q": "zzzz"}, []uuid.UUID{}},
	} {
		got, gotMeta := m10DecodeList[m10AdminUser](t, "admin users q "+tc.label, m10UsersGet(t, app, adminToken, tc.q))
		if int(gotMeta.Total) != len(tc.want) || len(got) != len(tc.want) {
			t.Errorf("admin users q %s = %d items total=%d, want %d", tc.label, len(got), gotMeta.Total, len(tc.want))
			continue
		}
		for i, want := range tc.want {
			if got[i].ID != want.String() {
				t.Errorf("admin users q %s[%d] = %s, want %s", tc.label, i, got[i].ID, want)
			}
		}
	}

	// Pagination.
	page1, page1Meta := m10DecodeList[m10AdminUser](t, "admin users page 1", m10UsersGet(t, app, adminToken, urlValues{"limit": "2", "page": "1"}))
	if len(page1) != 2 || page1Meta.Total != 4 || page1Meta.TotalPages != 2 || page1Meta.Page != 1 {
		t.Fatalf("admin users page1 = %d meta=%+v", len(page1), page1Meta)
	}
	page2, page2Meta := m10DecodeList[m10AdminUser](t, "admin users page 2", m10UsersGet(t, app, adminToken, urlValues{"limit": "2", "page": "2"}))
	if len(page2) != 2 || page2Meta.Total != 4 || page2Meta.TotalPages != 2 || page2Meta.Page != 2 {
		t.Fatalf("admin users page2 = %d meta=%+v", len(page2), page2Meta)
	}
	if page1[0].ID != carolID.String() || page1[1].ID != bobID.String() ||
		page2[0].ID != aliceID.String() || page2[1].ID != adminID.String() {
		t.Errorf("admin users paging = %s,%s / %s,%s", page1[0].ID, page1[1].ID, page2[0].ID, page2[1].ID)
	}

	// Detail: aggregates + addressesCount + latest five paid orders.
	detail := m10DecodeData[m10AdminUserDetail](t, "admin user detail alice", m10UserDetailGet(t, app, adminToken, aliceID.String()), http.StatusOK)
	if detail.ID != aliceID.String() || detail.OrderCount != 6 || detail.LifetimeValuePaise != wantLifetime ||
		detail.AddressesCount != 2 || detail.Role != "customer" {
		t.Errorf("alice detail = %+v, want count 6 value %d addresses 2", detail, wantLifetime)
	}
	if len(detail.RecentOrders) != 5 {
		t.Fatalf("alice recentOrders = %d, want 5", len(detail.RecentOrders))
	}
	wantRecent := []m7Order{A6, A5, A4, A3, A2}
	for i, want := range wantRecent {
		got := detail.RecentOrders[i]
		if got.ID != want.ID || got.OrderNumber != want.OrderNumber || got.TotalPaise != want.TotalPaise {
			t.Errorf("alice recentOrders[%d] = id %s total %d, want %s/%d", i, got.ID, got.TotalPaise, want.ID, want.TotalPaise)
		}
		if got.ItemCount < 1 || len(got.ItemsPreview) < 1 || got.Currency != "INR" {
			t.Errorf("alice recentOrders[%d] summary = %+v", i, got)
		}
	}
	if detail.RecentOrders[3].Status != "cancelled" {
		t.Errorf("alice recentOrders[3].status = %q, want cancelled paid order included", detail.RecentOrders[3].Status)
	}
	for _, recent := range detail.RecentOrders {
		if recent.ID == pending.Order.ID || recent.ID == A1.ID {
			t.Errorf("alice recentOrders unexpectedly includes %s", recent.ID)
		}
	}

	// Empty recentOrders must be an empty array, not null.
	bobDetail := m10DecodeData[m10AdminUserDetail](t, "admin user detail bob", m10UserDetailGet(t, app, adminToken, bobID.String()), http.StatusOK)
	if bobDetail.AddressesCount != 0 || bobDetail.RecentOrders == nil || len(bobDetail.RecentOrders) != 0 || bobDetail.OrderCount != 0 {
		t.Errorf("bob detail = %+v, want empty aggregates", bobDetail)
	}
	carolDetail := m10DecodeData[m10AdminUserDetail](t, "admin user detail carol", m10UserDetailGet(t, app, adminToken, carolID.String()), http.StatusOK)
	if !carolDetail.IsBlocked {
		t.Errorf("carol detail isBlocked = false, want true")
	}

	// 404 for soft-deleted, malformed and unknown ids.
	for _, tc := range []struct{ label, id string }{
		{"deleted", danaID.String()},
		{"malformed", "not-a-uuid"},
		{"unknown", uuid.NewString()},
	} {
		w := m10UserDetailGet(t, app, adminToken, tc.id)
		m8ExpectNotFound(t, "admin user detail "+tc.label, w, "user not found")
	}

	// List validation errors.
	for _, tc := range []struct {
		label string
		query urlValues
		want  string
	}{
		{"q short", urlValues{"q": " a "}, "q|must be at least 2 characters"},
		{"q long", urlValues{"q": strings.Repeat("a", 121)}, "q|must be at most 120 characters"},
		{"role invalid", urlValues{"role": "manager"}, "role|must be one of customer, admin"},
		{"isBlocked invalid", urlValues{"isBlocked": "maybe"}, "isBlocked|must be a boolean"},
		{"page zero", urlValues{"page": "0"}, "page|must be at least 1"},
		{"page nan", urlValues{"page": "abc"}, "page|must be an integer"},
		{"limit zero", urlValues{"limit": "0"}, "limit|must be between 1 and 100"},
		{"limit big", urlValues{"limit": "101"}, "limit|must be between 1 and 100"},
		{"limit nan", urlValues{"limit": "abc"}, "limit|must be an integer"},
	} {
		w := m10UsersGet(t, app, adminToken, tc.query)
		m7ExpectValidationError(t, "admin users "+tc.label, w, tc.want)
	}
}

func TestM10AdminUserUpdateValidationAndNotFound(t *testing.T) {
	app := m8NewApp(t)
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)
	userID, _ := m7NewUser(t, app, "m10-users-validation@example.com")
	deletedID, _ := m7NewUser(t, app, "m10-users-deleted@example.com")
	m7Exec(t, app, `UPDATE users SET deleted_at = now() WHERE id = $1`, deletedID)

	// Strict JSON body handling.
	for _, tc := range []struct {
		label string
		body  any
	}{
		{"no body", nil},
		{"empty body", ""},
		{"malformed", `{"role":`},
		{"array", `[]`},
		{"unknown field", `{"role":"admin","extra":true}`},
		{"trailing json", `{"role":"admin"}{"role":"customer"}`},
		{"wrong type role", `{"role":5}`},
		{"wrong type isBlocked", `{"isBlocked":"yes"}`},
	} {
		w := m10UserPatch(t, app, adminToken, userID.String(), tc.body)
		m7ExpectInvalidBody(t, "admin user patch "+tc.label, w)
	}

	// Field validation.
	for _, tc := range []struct {
		label string
		body  any
		want  string
	}{
		{"empty object", map[string]any{}, "body|at least one field is required"},
		{"null role", `{"role":null}`, "role|must be one of customer, admin"},
		{"bad role", map[string]any{"role": "manager"}, "role|must be one of customer, admin"},
		{"blank role", map[string]any{"role": "   "}, "role|must be one of customer, admin"},
		{"null blocked", `{"isBlocked":null}`, "isBlocked|must be a boolean"},
	} {
		w := m10UserPatch(t, app, adminToken, userID.String(), tc.body)
		m7ExpectValidationError(t, "admin user patch "+tc.label, w, tc.want)
	}

	// 404 for malformed, unknown and soft-deleted users.
	for _, tc := range []struct{ label, id string }{
		{"malformed", "not-a-uuid"},
		{"unknown", uuid.NewString()},
		{"deleted", deletedID.String()},
	} {
		w := m10UserPatch(t, app, adminToken, tc.id, map[string]any{"isBlocked": true})
		m8ExpectNotFound(t, "admin user patch "+tc.label, w, "user not found")
	}

	// Self-protection guards.
	w := m10UserPatch(t, app, adminToken, adminID.String(), map[string]any{"isBlocked": true})
	m8ExpectInvalidState(t, "self block", w, "admins cannot block their own account")
	w = m10UserPatch(t, app, adminToken, adminID.String(), map[string]any{"role": "customer"})
	m8ExpectInvalidState(t, "self demote", w, "admins cannot demote their own account")
	w = m10UserPatch(t, app, adminToken, adminID.String(), map[string]any{"role": "customer", "isBlocked": true})
	m8ExpectInvalidState(t, "self block+demote", w, "admins cannot block their own account")

	// No audit rows from rejected mutations.
	if rows := m8AuditRows(t, app, "user.update"); len(rows) != 0 {
		t.Errorf("rejected user patches wrote audit rows: %+v", rows)
	}
	// Target user unchanged.
	detail := m10DecodeData[m10AdminUser](t, "validation user unchanged", m10UserDetailGet(t, app, adminToken, userID.String()), http.StatusOK)
	_ = detail
	if detail.ID != userID.String() || detail.Role != "customer" || detail.IsBlocked {
		t.Errorf("validation user changed: %+v", detail)
	}
}

func TestM10AdminUserUpdateRevocationAuditAndUnblock(t *testing.T) {
	app := m8NewApp(t)
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	// Bob: customer -> admin (no revocation) -> customer (revoke refresh tokens).
	m3FlushRateLimits(t, app)
	bobEmail := "m10-users-bob-mut@example.com"
	bobAuth := registerAndVerify(t, app, bobEmail, m7Password)
	bobID := m3UserID(t, app.pool, bobEmail)
	bobToken := bobAuth.AccessToken
	if got := m10ActiveRefreshTokens(t, app, bobID); got != 1 {
		t.Fatalf("bob active refresh tokens = %d, want 1", got)
	}

	w := m10UserPatch(t, app, adminToken, bobID.String(), map[string]any{"role": "admin"})
	bobAdmin := m10DecodeData[m10AdminUser](t, "promote bob", w, http.StatusOK)
	if bobAdmin.ID != bobID.String() || bobAdmin.Role != "admin" || !bobAdmin.EmailVerified || bobAdmin.IsBlocked {
		t.Errorf("promote bob response = %+v", bobAdmin)
	}
	if got := m10ActiveRefreshTokens(t, app, bobID); got != 1 {
		t.Errorf("bob active refresh tokens after promotion = %d, want 1 (not revoked)", got)
	}
	// Promoted user's existing access token is now authorized as admin.
	w = m10DashboardGet(t, app, bobToken, "range=today")
	m10DecodeData[m10Dashboard](t, "bob admin dashboard", w, http.StatusOK)

	w = m10UserPatch(t, app, adminToken, bobID.String(), map[string]any{"role": "customer"})
	bobCustomer := m10DecodeData[m10AdminUser](t, "demote bob", w, http.StatusOK)
	if bobCustomer.Role != "customer" || bobCustomer.IsBlocked {
		t.Errorf("demote bob response = %+v", bobCustomer)
	}
	if got := m10ActiveRefreshTokens(t, app, bobID); got != 0 {
		t.Errorf("bob active refresh tokens after demotion = %d, want 0", got)
	}
	w = m3AppRefresh(t, app, bobAuth.RefreshToken)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
	w = m10DashboardGet(t, app, bobToken, "range=today")
	m7ExpectError(t, "demoted bob admin access", w, http.StatusForbidden, response.CodeForbidden, "insufficient permissions")

	bobAudits := m10AuditRowsForEntity(t, app, "user.update", bobID.String())
	if len(bobAudits) != 2 {
		t.Fatalf("bob audit rows = %d, want 2", len(bobAudits))
	}
	promoteAudit := m10FindAuditRow(bobAudits, "role", map[string]any{"from": "customer", "to": "admin"})
	demoteAudit := m10FindAuditRow(bobAudits, "role", map[string]any{"from": "admin", "to": "customer"})
	if promoteAudit == nil || demoteAudit == nil {
		t.Fatalf("bob audit role metadata = %+v", bobAudits)
	}
	for _, audit := range []*m8AuditRow{promoteAudit, demoteAudit} {
		if audit.ActorUserID == nil || *audit.ActorUserID != adminID {
			t.Errorf("bob audit actor = %v, want %s", audit.ActorUserID, adminID)
		}
		if audit.EntityType == nil || *audit.EntityType != "user" {
			t.Errorf("bob audit entityType = %v, want user", audit.EntityType)
		}
		if _, hasBlocked := audit.Metadata["isBlocked"]; hasBlocked {
			t.Errorf("bob role-only audit has isBlocked metadata: %v", audit.Metadata)
		}
	}

	// Carol: block -> tokens revoked, access/login/refresh rejected.
	m3FlushRateLimits(t, app)
	carolEmail := "m10-users-carol-mut@example.com"
	carolAuth := registerAndVerify(t, app, carolEmail, m7Password)
	carolID := m3UserID(t, app.pool, carolEmail)
	carolToken := carolAuth.AccessToken
	w = m10UserPatch(t, app, adminToken, carolID.String(), map[string]any{"isBlocked": true})
	carolBlocked := m10DecodeData[m10AdminUser](t, "block carol", w, http.StatusOK)
	if carolBlocked.ID != carolID.String() || !carolBlocked.IsBlocked || carolBlocked.Role != "customer" {
		t.Errorf("block carol response = %+v", carolBlocked)
	}
	if got := m10ActiveRefreshTokens(t, app, carolID); got != 0 {
		t.Errorf("carol active refresh tokens after block = %d, want 0", got)
	}
	w = app.do(t, http.MethodGet, "/api/v1/auth/me", nil, withBearer(carolToken))
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)
	if env := m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden); env.Error.Message != "account is blocked" {
		t.Errorf("blocked access message = %q, want account is blocked", env.Error.Message)
	}
	w = m3AppRefresh(t, app, carolAuth.RefreshToken)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
	m3FlushRateLimits(t, app)
	w = m3Login(t, app, carolEmail, m7Password)
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)
	if env := m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden); env.Error.Message != "account is blocked" {
		t.Errorf("blocked login message = %q, want account is blocked", env.Error.Message)
	}

	carolAudits := m10AuditRowsForEntity(t, app, "user.update", carolID.String())
	if len(carolAudits) != 1 {
		t.Fatalf("carol audit rows after block = %d, want 1", len(carolAudits))
	}
	blockAudit := m10FindAuditRow(carolAudits, "isBlocked", map[string]any{"from": false, "to": true})
	if blockAudit == nil {
		t.Fatalf("carol block audit metadata = %+v", carolAudits[0].Metadata)
	}
	if _, hasRole := blockAudit.Metadata["role"]; hasRole {
		t.Errorf("carol block audit has role metadata: %v", blockAudit.Metadata)
	}

	// Unblock Carol: login works again, audit appended, old refresh family stays revoked.
	w = m10UserPatch(t, app, adminToken, carolID.String(), map[string]any{"isBlocked": false})
	carolUnblocked := m10DecodeData[m10AdminUser](t, "unblock carol", w, http.StatusOK)
	if carolUnblocked.IsBlocked || carolUnblocked.ID != carolID.String() {
		t.Errorf("unblock carol response = %+v", carolUnblocked)
	}
	m3FlushRateLimits(t, app)
	w = m3Login(t, app, carolEmail, m7Password)
	if w.Code != http.StatusOK {
		t.Fatalf("unblocked login status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	w = m3AppRefresh(t, app, carolAuth.RefreshToken)
	m3ExpectError(t, w, http.StatusUnauthorized, response.CodeTokenReused)
	carolAudits = m10AuditRowsForEntity(t, app, "user.update", carolID.String())
	if len(carolAudits) != 2 {
		t.Fatalf("carol audit rows after unblock = %d, want 2", len(carolAudits))
	}
	if unblockAudit := m10FindAuditRow(carolAudits, "isBlocked", map[string]any{"from": true, "to": false}); unblockAudit == nil {
		t.Errorf("carol unblock audit missing: %+v", carolAudits)
	}

	// Dave: combined role + blocked update records both metadata fields and revokes tokens.
	m3FlushRateLimits(t, app)
	daveEmail := "m10-users-dave-mut@example.com"
	daveAuth := registerAndVerify(t, app, daveEmail, m7Password)
	daveID := m3UserID(t, app.pool, daveEmail)
	w = m10UserPatch(t, app, adminToken, daveID.String(), map[string]any{"role": "admin", "isBlocked": true})
	dave := m10DecodeData[m10AdminUser](t, "update dave combined", w, http.StatusOK)
	if dave.Role != "admin" || !dave.IsBlocked {
		t.Errorf("dave combined response = %+v", dave)
	}
	if got := m10ActiveRefreshTokens(t, app, daveID); got != 0 {
		t.Errorf("dave active refresh tokens after block = %d, want 0", got)
	}
	w = app.do(t, http.MethodGet, "/api/v1/auth/me", nil, withBearer(daveAuth.AccessToken))
	m3ExpectError(t, w, http.StatusForbidden, response.CodeForbidden)
	daveAudits := m10AuditRowsForEntity(t, app, "user.update", daveID.String())
	if len(daveAudits) != 1 {
		t.Fatalf("dave audit rows = %d, want 1", len(daveAudits))
	}
	if m10FindAuditRow(daveAudits, "role", map[string]any{"from": "customer", "to": "admin"}) == nil ||
		m10FindAuditRow(daveAudits, "isBlocked", map[string]any{"from": false, "to": true}) == nil {
		t.Errorf("dave audit metadata = %+v, want role and isBlocked", daveAudits[0].Metadata)
	}
}

func m3AppRefresh(t *testing.T, app *m3App, refreshToken string) *httptest.ResponseRecorder {
	t.Helper()
	return app.do(t, http.MethodPost, "/api/v1/auth/refresh", nil, withRefreshCookie(refreshToken))
}

func TestM10AdminLastActiveAdminGuardService(t *testing.T) {
	app := m8NewApp(t)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)
	svc, err := admin.NewService(app.cfg, nil, app.pool)
	if err != nil {
		t.Fatalf("admin.NewService: %v", err)
	}
	actorID := uuid.NewString()

	// Demote last active admin.
	req := admin.AdminUserUpdateRequest{}
	req.Role.Set = true
	req.Role.Value = "customer"
	_, err = svc.UpdateUser(context.Background(), uuid.MustParse(actorID), adminID.String(), req)
	var httpErr *admin.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("last admin demote error = %T (%v), want *admin.HTTPError", err, err)
	}
	if httpErr.Status != http.StatusUnprocessableEntity || httpErr.Code != response.CodeInvalidState ||
		httpErr.Message != "cannot remove or block the last active admin" {
		t.Errorf("last admin demote error = %d %s %q", httpErr.Status, httpErr.Code, httpErr.Message)
	}

	// Block last active admin.
	req = admin.AdminUserUpdateRequest{}
	req.IsBlocked.Set = true
	req.IsBlocked.Value = true
	_, err = svc.UpdateUser(context.Background(), uuid.MustParse(actorID), adminID.String(), req)
	httpErr = nil
	if !errors.As(err, &httpErr) {
		t.Fatalf("last admin block error = %T (%v), want *admin.HTTPError", err, err)
	}
	if httpErr.Status != http.StatusUnprocessableEntity || httpErr.Code != response.CodeInvalidState ||
		httpErr.Message != "cannot remove or block the last active admin" {
		t.Errorf("last admin block error = %d %s %q", httpErr.Status, httpErr.Code, httpErr.Message)
	}

	var role string
	var blocked bool
	if err := app.pool.QueryRow(context.Background(), `SELECT role, is_blocked FROM users WHERE id = $1`, adminID).Scan(&role, &blocked); err != nil {
		t.Fatalf("reload admin row: %v", err)
	}
	if role != "admin" || blocked {
		t.Errorf("last admin after guarded updates = role %q blocked %v, want admin/false", role, blocked)
	}
	if rows := m8AuditRows(t, app, "user.update"); len(rows) != 0 {
		t.Errorf("guarded last-admin updates wrote audit rows: %+v", rows)
	}
}
