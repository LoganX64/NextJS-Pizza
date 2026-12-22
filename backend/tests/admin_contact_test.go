package tests

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func m9AdminContactListDo(t *testing.T, app *m3App, token string, query urlValues) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m8PathWithQuery(m9AdminContactPath, query), token, nil)
}

func m9AdminContactDetailDo(t *testing.T, app *m3App, token, id string) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodGet, m9AdminContactPath+"/"+id, token, nil)
}

func m9AdminContactPatchDo(t *testing.T, app *m3App, token, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPatch, m9AdminContactPath+"/"+id, token, body)
}

func m9AdminContactReplyDo(t *testing.T, app *m3App, token, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return m7Do(t, app, http.MethodPost, m9AdminContactPath+"/"+id+"/reply", token, body)
}

func m9DecodeContactMessageObject(t *testing.T, label string, raw json.RawMessage) m9ContactMessage {
	t.Helper()
	obj := m5JSONObject(t, label, raw)
	m5AssertExactKeys(t, label, obj, m9ContactMessageKeys...)
	return m5Unmarshal[m9ContactMessage](t, raw, label)
}

func m9DecodeContactMessageOK(t *testing.T, label string, w *httptest.ResponseRecorder) m9ContactMessage {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data")
	return m9DecodeContactMessageObject(t, label+" data", env.Data)
}

func m9DecodeContactListOK(t *testing.T, label string, w *httptest.ResponseRecorder) ([]m9ContactMessage, m7PageMeta) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200 (body=%q)", label, w.Code, w.Body.String())
	}
	m7AssertNoStore(t, label, w)
	env, top := m5DecodeEnvelope(t, w)
	m5AssertExactKeys(t, label+" envelope", top, "data", "meta")
	metaObj := m5JSONObject(t, label+" meta", env.Meta)
	m5AssertExactKeys(t, label+" meta", metaObj, m7PageMetaKeys...)
	rawItems := m5JSONArray(t, label+" data", env.Data)
	items := make([]m9ContactMessage, 0, len(rawItems))
	for i, raw := range rawItems {
		itemLabel := fmt.Sprintf("%s data[%d]", label, i)
		items = append(items, m9DecodeContactMessageObject(t, itemLabel, raw))
	}
	return items, m5Unmarshal[m7PageMeta](t, env.Meta, label+" meta")
}

func m9AssertContactIDs(t *testing.T, label string, items []m9ContactMessage, want ...uuid.UUID) {
	t.Helper()
	if len(items) != len(want) {
		t.Fatalf("%s: len = %d, want %d", label, len(items), len(want))
	}
	for i := range want {
		if items[i].ID != want[i].String() {
			t.Errorf("%s[%d].id = %s, want %s", label, i, items[i].ID, want[i])
		}
	}
}

func m9AssertPageMeta(t *testing.T, label string, got, want m7PageMeta) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %+v, want %+v", label, got, want)
	}
}

func TestM9AdminContactInboxListFiltersAndPagination(t *testing.T) {
	app := m7NewApp(t)
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)
	userID, _ := m7NewUser(t, app, "m9-inbox-owner@example.com")

	base := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	repliedAt := base.Add(4 * time.Second)
	new1 := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Alice Anderson", Email: "alice@example.com", Subject: "General enquiry",
		Message: "Question about hours", Status: "new", IP: m6StringPtr("203.0.113.1"),
		CreatedAt: base.Add(1 * time.Second),
	})
	read1 := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Bob Brown", Email: "bob@example.com", Subject: "Order support",
		Message: "My order is late", Status: "read", IP: m6StringPtr("203.0.113.2"),
		CreatedAt: base.Add(2 * time.Second),
	})
	replied1 := m9InsertContactMessage(t, app, m9ContactFixture{
		UserID: &userID, Name: "Cara Clark", Email: "cara@example.com", Subject: "Feedback",
		Message: "Great pizza!", Status: "replied", AdminNote: m6StringPtr("Shared with kitchen"),
		RepliedByUserID: &adminID, RepliedAt: &repliedAt, IP: m6StringPtr("203.0.113.3"),
		CreatedAt: base.Add(3 * time.Second),
	})
	closed1 := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Dan Davis", Email: "dan@example.com", Subject: "Partnership",
		Message: "Let us collaborate", Status: "closed", IP: m6StringPtr("203.0.113.4"),
		CreatedAt: base.Add(4 * time.Second),
	})
	new2 := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Eve Evans", Email: "eve@example.com", Subject: "Catering & events",
		Message: "Party for 50 guests", Status: "new", IP: m6StringPtr("203.0.113.5"),
		CreatedAt: base.Add(5 * time.Second),
	})

	// Default listing is newest first with PageMeta.
	items, meta := m9DecodeContactListOK(t, "default list", m9AdminContactListDo(t, app, adminToken, nil))
	m9AssertContactIDs(t, "default list", items, new2, closed1, replied1, read1, new1)
	m9AssertPageMeta(t, "default meta", meta, m7PageMeta{Page: 1, Limit: 20, Total: 5, TotalPages: 1})

	items, _ = m9DecodeContactListOK(t, "default list fields", m9AdminContactListDo(t, app, adminToken, nil))
	repliedItem := items[2]
	m6AssertString(t, "replied name", repliedItem.Name, "Cara Clark")
	m6AssertString(t, "replied email", repliedItem.Email, "cara@example.com")
	m6AssertString(t, "replied subject", repliedItem.Subject, "Feedback")
	m6AssertString(t, "replied message", repliedItem.Message, "Great pizza!")
	m6AssertString(t, "replied status", repliedItem.Status, "replied")
	m6AssertStringPtr(t, "replied userId", repliedItem.UserID, m6StringPtr(userID.String()))
	m6AssertStringPtr(t, "replied adminNote", repliedItem.AdminNote, m6StringPtr("Shared with kitchen"))
	m6AssertStringPtr(t, "replied repliedAt", repliedItem.RepliedAt, m6StringPtr(repliedAt.Format(time.RFC3339)))
	m6AssertString(t, "replied createdAt", repliedItem.CreatedAt, base.Add(3*time.Second).Format(time.RFC3339))
	m6AssertString(t, "replied updatedAt", repliedItem.UpdatedAt, base.Add(3*time.Second).Format(time.RFC3339))
	firstItem := items[4]
	m6AssertStringPtr(t, "new1 userId", firstItem.UserID, nil)
	m6AssertStringPtr(t, "new1 adminNote", firstItem.AdminNote, nil)
	m6AssertStringPtr(t, "new1 repliedAt", firstItem.RepliedAt, nil)

	// Status filter.
	for _, tc := range []struct {
		status string
		want   []uuid.UUID
	}{
		{"new", []uuid.UUID{new2, new1}},
		{"read", []uuid.UUID{read1}},
		{"replied", []uuid.UUID{replied1}},
		{"closed", []uuid.UUID{closed1}},
	} {
		items, meta = m9DecodeContactListOK(t, "status "+tc.status, m9AdminContactListDo(t, app, adminToken, urlValues{"status": tc.status}))
		m9AssertContactIDs(t, "status "+tc.status, items, tc.want...)
		if meta.Total != int64(len(tc.want)) {
			t.Errorf("status %s meta.total = %d, want %d", tc.status, meta.Total, len(tc.want))
		}
	}

	// Search is trimmed, case-insensitive over name, email, subject and message.
	for _, tc := range []struct {
		label string
		q     string
		want  []uuid.UUID
	}{
		{"name", "ALICE", []uuid.UUID{new1}},
		{"email", "bob@EXAMPLE.com", []uuid.UUID{read1}},
		{"subject", "partnership", []uuid.UUID{closed1}},
		{"message", "pizza!", []uuid.UUID{replied1}},
		{"trimmed", "  late  ", []uuid.UUID{read1}},
	} {
		items, meta = m9DecodeContactListOK(t, "q "+tc.label, m9AdminContactListDo(t, app, adminToken, urlValues{"q": tc.q}))
		m9AssertContactIDs(t, "q "+tc.label, items, tc.want...)
		if meta.Total != int64(len(tc.want)) || meta.TotalPages != 1 {
			t.Errorf("q %s meta = %+v, want total=%d totalPages=1", tc.label, meta, len(tc.want))
		}
	}
	items, meta = m9DecodeContactListOK(t, "q no match", m9AdminContactListDo(t, app, adminToken, urlValues{"q": "zzz-no-match"}))
	if len(items) != 0 {
		t.Errorf("q no match items = %d, want 0", len(items))
	}
	m9AssertPageMeta(t, "q no match meta", meta, m7PageMeta{Page: 1, Limit: 20, Total: 0, TotalPages: 0})

	items, meta = m9DecodeContactListOK(t, "combined status and q", m9AdminContactListDo(t, app, adminToken, urlValues{"status": "new", "q": "party"}))
	m9AssertContactIDs(t, "combined status and q", items, new2)
	m9AssertPageMeta(t, "combined meta", meta, m7PageMeta{Page: 1, Limit: 20, Total: 1, TotalPages: 1})

	// Pagination.
	items, meta = m9DecodeContactListOK(t, "page 1 limit 2", m9AdminContactListDo(t, app, adminToken, urlValues{"limit": "2"}))
	m9AssertContactIDs(t, "page 1 limit 2", items, new2, closed1)
	m9AssertPageMeta(t, "page 1 limit 2 meta", meta, m7PageMeta{Page: 1, Limit: 2, Total: 5, TotalPages: 3})
	items, meta = m9DecodeContactListOK(t, "page 2 limit 2", m9AdminContactListDo(t, app, adminToken, urlValues{"page": "2", "limit": "2"}))
	m9AssertContactIDs(t, "page 2 limit 2", items, replied1, read1)
	m9AssertPageMeta(t, "page 2 limit 2 meta", meta, m7PageMeta{Page: 2, Limit: 2, Total: 5, TotalPages: 3})
	items, meta = m9DecodeContactListOK(t, "page 3 limit 2", m9AdminContactListDo(t, app, adminToken, urlValues{"page": "3", "limit": "2"}))
	m9AssertContactIDs(t, "page 3 limit 2", items, new1)
	items, meta = m9DecodeContactListOK(t, "page 4 limit 2", m9AdminContactListDo(t, app, adminToken, urlValues{"page": "4", "limit": "2"}))
	if len(items) != 0 {
		t.Errorf("page 4 limit 2 items = %d, want 0", len(items))
	}
	m9AssertPageMeta(t, "page 4 limit 2 meta", meta, m7PageMeta{Page: 4, Limit: 2, Total: 5, TotalPages: 3})
	items, meta = m9DecodeContactListOK(t, "new page 2 limit 1", m9AdminContactListDo(t, app, adminToken, urlValues{"status": "new", "page": "2", "limit": "1"}))
	m9AssertContactIDs(t, "new page 2 limit 1", items, new1)
	m9AssertPageMeta(t, "new page 2 limit 1 meta", meta, m7PageMeta{Page: 2, Limit: 1, Total: 2, TotalPages: 2})

	// Accepted boundary query values.
	items, meta = m9DecodeContactListOK(t, "q max length", m9AdminContactListDo(t, app, adminToken, urlValues{"q": strings.Repeat("a", 120)}))
	if len(items) != 0 {
		t.Errorf("q max length items = %d, want 0", len(items))
	}
	items, _ = m9DecodeContactListOK(t, "blank q", m9AdminContactListDo(t, app, adminToken, urlValues{"q": "   "}))
	m9AssertContactIDs(t, "blank q", items, new2, closed1, replied1, read1, new1)

	// Validation aggregates page/limit before service filters.
	for _, tc := range []struct {
		label   string
		query   urlValues
		details []string
	}{
		{"invalid status", urlValues{"status": "bogus"}, []string{"status|must be one of new, read, replied, closed"}},
		{"uppercase status", urlValues{"status": "NEW"}, []string{"status|must be one of new, read, replied, closed"}},
		{"q too long", urlValues{"q": strings.Repeat("x", 121)}, []string{"q|must be at most 120 characters"}},
		{"page zero", urlValues{"page": "0"}, []string{"page|must be at least 1"}},
		{"page negative", urlValues{"page": "-2"}, []string{"page|must be at least 1"}},
		{"page not integer", urlValues{"page": "abc"}, []string{"page|must be an integer"}},
		{"page decimal", urlValues{"page": "1.5"}, []string{"page|must be an integer"}},
		{"limit zero", urlValues{"limit": "0"}, []string{"limit|must be between 1 and 100"}},
		{"limit too high", urlValues{"limit": "101"}, []string{"limit|must be between 1 and 100"}},
		{"limit not integer", urlValues{"limit": "abc"}, []string{"limit|must be an integer"}},
		{"page and limit", urlValues{"page": "0", "limit": "101"}, []string{"page|must be at least 1", "limit|must be between 1 and 100"}},
		{"status and q", urlValues{"status": "bad", "q": strings.Repeat("x", 121)}, []string{"status|must be one of new, read, replied, closed", "q|must be at most 120 characters"}},
	} {
		w := m9AdminContactListDo(t, app, adminToken, tc.query)
		m7ExpectValidationError(t, "list validation "+tc.label, w, tc.details...)
	}
}

func TestM9AdminContactDetailAndTriage(t *testing.T) {
	app := m7NewApp(t)
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	base := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	msgID := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Ada Lovelace", Email: "ada@example.com", Subject: "Order support",
		Message: "Cold pizza", Status: "new", IP: m6StringPtr("203.0.113.50"),
		CreatedAt: base,
	})

	// Detail returns exact OpenAPI keys and values.
	detail := m9DecodeContactMessageOK(t, "contact detail", m9AdminContactDetailDo(t, app, adminToken, msgID.String()))
	m6AssertString(t, "detail id", detail.ID, msgID.String())
	m6AssertString(t, "detail name", detail.Name, "Ada Lovelace")
	m6AssertString(t, "detail email", detail.Email, "ada@example.com")
	m6AssertString(t, "detail subject", detail.Subject, "Order support")
	m6AssertString(t, "detail message", detail.Message, "Cold pizza")
	m6AssertString(t, "detail status", detail.Status, "new")
	m6AssertStringPtr(t, "detail userId", detail.UserID, nil)
	m6AssertStringPtr(t, "detail adminNote", detail.AdminNote, nil)
	m6AssertStringPtr(t, "detail repliedAt", detail.RepliedAt, nil)
	m6AssertString(t, "detail createdAt", detail.CreatedAt, base.Format(time.RFC3339))
	m6AssertString(t, "detail updatedAt", detail.UpdatedAt, base.Format(time.RFC3339))

	// Malformed and unknown ids return 404.
	for _, tc := range []struct {
		label string
		id    string
	}{
		{"malformed detail id", "not-a-uuid"},
		{"unknown detail id", uuid.NewString()},
	} {
		w := m9AdminContactDetailDo(t, app, adminToken, tc.id)
		m7ExpectError(t, tc.label, w, http.StatusNotFound, response.CodeNotFound, "contact message not found")
	}

	// Free status transitions among the four values, audited per change.
	transitions := []struct{ from, to string }{
		{"new", "read"},
		{"read", "closed"},
		{"closed", "replied"},
		{"replied", "new"},
	}
	for i, tr := range transitions {
		w := m9AdminContactPatchDo(t, app, adminToken, msgID.String(), map[string]any{"status": tr.to})
		msg := m9DecodeContactMessageOK(t, "patch status "+tr.to, w)
		m6AssertString(t, "patched status", msg.Status, tr.to)
		if msg.RepliedAt != nil {
			t.Errorf("PATCH status=%s set repliedAt = %s, want null", tr.to, *msg.RepliedAt)
		}
		updatedAt := m7ParseTime(t, "patched updatedAt", msg.UpdatedAt)
		if !updatedAt.After(base) {
			t.Errorf("patched updatedAt = %s, want after %s", updatedAt, base)
		}
		audits := m8AuditRows(t, app, "contact.status.update")
		if len(audits) != i+1 {
			t.Fatalf("audit rows after transition %d = %d, want %d", i, len(audits), i+1)
		}
		audit := audits[i]
		if audit.ActorUserID == nil || *audit.ActorUserID != adminID {
			t.Errorf("transition %d audit actor = %v, want admin %s", i, audit.ActorUserID, adminID)
		}
		if audit.EntityType == nil || *audit.EntityType != "contact_message" || audit.EntityID == nil || *audit.EntityID != msgID.String() {
			t.Errorf("transition %d audit entity = %v/%v, want contact_message/%s", i, audit.EntityType, audit.EntityID, msgID)
		}
		if audit.Metadata["from"] != tr.from || audit.Metadata["to"] != tr.to {
			t.Errorf("transition %d audit metadata = %v, want from=%s to=%s", i, audit.Metadata, tr.from, tr.to)
		}
		if _, ok := audit.Metadata["adminNote"]; ok {
			t.Errorf("transition %d audit metadata unexpectedly has adminNote: %v", i, audit.Metadata)
		}
		if len(audit.Metadata) != 2 {
			t.Errorf("transition %d audit metadata = %v, want only from/to", i, audit.Metadata)
		}
	}
	row := m9ContactByID(t, app, msgID)
	if row.RepliedByUserID != nil || row.RepliedAt != nil {
		t.Errorf("PATCH transitions set replied metadata: by=%v at=%v", row.RepliedByUserID, row.RepliedAt)
	}

	// adminNote trimming, combined update, null clear and blank clear.
	w := m9AdminContactPatchDo(t, app, adminToken, msgID.String(), map[string]any{"adminNote": "  Needs follow-up  "})
	msg := m9DecodeContactMessageOK(t, "patch note", w)
	m6AssertString(t, "note status unchanged", msg.Status, "new")
	m6AssertStringPtr(t, "note value", msg.AdminNote, m6StringPtr("Needs follow-up"))
	audits := m8AuditRows(t, app, "contact.status.update")
	if len(audits) != 5 {
		t.Fatalf("audit rows after note patch = %d, want 5", len(audits))
	}
	if audits[4].Metadata["from"] != "new" || audits[4].Metadata["to"] != "new" || audits[4].Metadata["adminNote"] != "Needs follow-up" {
		t.Errorf("note audit metadata = %v", audits[4].Metadata)
	}

	w = m9AdminContactPatchDo(t, app, adminToken, msgID.String(), map[string]any{"status": "read", "adminNote": "  Escalated  "})
	msg = m9DecodeContactMessageOK(t, "patch status and note", w)
	m6AssertString(t, "combined status", msg.Status, "read")
	m6AssertStringPtr(t, "combined note", msg.AdminNote, m6StringPtr("Escalated"))
	audits = m8AuditRows(t, app, "contact.status.update")
	if len(audits) != 6 || audits[5].Metadata["from"] != "new" || audits[5].Metadata["to"] != "read" || audits[5].Metadata["adminNote"] != "Escalated" {
		t.Errorf("combined audit = %+v", audits)
	}

	w = m9AdminContactPatchDo(t, app, adminToken, msgID.String(), map[string]any{"adminNote": nil})
	msg = m9DecodeContactMessageOK(t, "patch clear note", w)
	m6AssertStringPtr(t, "cleared note", msg.AdminNote, nil)
	audits = m8AuditRows(t, app, "contact.status.update")
	if len(audits) != 7 {
		t.Fatalf("audit rows after null note = %d, want 7", len(audits))
	}
	if val, ok := audits[6].Metadata["adminNote"]; !ok || val != nil {
		t.Errorf("null note audit adminNote = %v (present=%v), want explicit null", val, ok)
	}

	w = m9AdminContactPatchDo(t, app, adminToken, msgID.String(), map[string]any{"adminNote": "   "})
	msg = m9DecodeContactMessageOK(t, "patch blank note", w)
	m6AssertStringPtr(t, "blank note", msg.AdminNote, nil)
	audits = m8AuditRows(t, app, "contact.status.update")
	if len(audits) != 8 {
		t.Fatalf("audit rows after blank note = %d, want 8", len(audits))
	}
	if val, ok := audits[7].Metadata["adminNote"]; !ok || val != nil {
		t.Errorf("blank note audit adminNote = %v (present=%v), want explicit null", val, ok)
	}

	// Empty object is an accepted no-op that still audits from=to.
	w = m9AdminContactPatchDo(t, app, adminToken, msgID.String(), map[string]any{})
	msg = m9DecodeContactMessageOK(t, "patch empty object", w)
	m6AssertString(t, "noop status", msg.Status, "read")
	m6AssertStringPtr(t, "noop note", msg.AdminNote, nil)
	audits = m8AuditRows(t, app, "contact.status.update")
	if len(audits) != 9 {
		t.Fatalf("audit rows after empty patch = %d, want 9", len(audits))
	}
	if audits[8].Metadata["from"] != "read" || audits[8].Metadata["to"] != "read" {
		t.Errorf("noop audit metadata = %v", audits[8].Metadata)
	}
	if _, ok := audits[8].Metadata["adminNote"]; ok {
		t.Errorf("noop audit unexpectedly has adminNote: %v", audits[8].Metadata)
	}

	// Validation and strict-body errors write nothing and do not audit.
	beforeRow := m9ContactByID(t, app, msgID)
	for _, body := range []any{
		map[string]any{"status": "bogus"},
		map[string]any{"status": "NEW"},
		map[string]any{"status": nil},
	} {
		w = m9AdminContactPatchDo(t, app, adminToken, msgID.String(), body)
		m7ExpectValidationError(t, "patch invalid status", w, "status|must be one of new, read, replied, closed")
	}
	for _, tc := range []struct {
		label string
		body  any
	}{
		{"nil body", nil},
		{"empty body", ""},
		{"malformed json", "{"},
		{"array body", "[]"},
		{"unknown field", `{"status":"read","extra":1}`},
		{"trailing tokens", `{"status":"read"} {"x":1}`},
		{"wrong status type", `{"status":123}`},
		{"wrong note type", `{"adminNote":123}`},
	} {
		w = m9AdminContactPatchDo(t, app, adminToken, msgID.String(), tc.body)
		m7ExpectInvalidBody(t, "patch invalid body "+tc.label, w)
	}
	afterRow := m9ContactByID(t, app, msgID)
	if !afterRow.UpdatedAt.Equal(beforeRow.UpdatedAt) || afterRow.Status != beforeRow.Status || (afterRow.AdminNote == nil) != (beforeRow.AdminNote == nil) {
		t.Errorf("validation errors mutated row: before=%+v after=%+v", beforeRow, afterRow)
	}
	if got := len(m8AuditRows(t, app, "contact.status.update")); got != 9 {
		t.Errorf("audit rows after validation errors = %d, want 9", got)
	}

	// Unknown/malformed ids return 404; validation precedes id lookup.
	for _, tc := range []struct {
		label string
		id    string
	}{
		{"malformed patch id", "not-a-uuid"},
		{"unknown patch id", uuid.NewString()},
	} {
		w = m9AdminContactPatchDo(t, app, adminToken, tc.id, map[string]any{"status": "read"})
		m7ExpectError(t, tc.label, w, http.StatusNotFound, response.CodeNotFound, "contact message not found")
	}
	w = m9AdminContactPatchDo(t, app, adminToken, uuid.NewString(), map[string]any{"status": "bogus"})
	m7ExpectValidationError(t, "patch validation before id lookup", w, "status|must be one of new, read, replied, closed")
	if got := len(m8AuditRows(t, app, "contact.status.update")); got != 9 {
		t.Errorf("audit rows after unknown id patches = %d, want 9", got)
	}
}

func TestM9AdminContactReply(t *testing.T) {
	app := m7NewApp(t)
	adminToken := m7AdminToken(t, app)
	adminID := m3UserID(t, app.pool, app.cfg.AdminEmail)

	base := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	msgID := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Ada Lovelace", Email: "ada@example.com", Subject: "Order support",
		Message: "Cold pizza", Status: "new", CreatedAt: base,
	})

	// Validation and strict bodies reject before any writes or emails.
	for _, tc := range []struct {
		label string
		body  any
	}{
		{"missing message", map[string]any{}},
		{"blank message", map[string]any{"message": "   "}},
		{"null message", map[string]any{"message": nil}},
	} {
		w := m9AdminContactReplyDo(t, app, adminToken, msgID.String(), tc.body)
		m7ExpectValidationError(t, "reply "+tc.label, w, "message|is required")
	}
	w := m9AdminContactReplyDo(t, app, adminToken, msgID.String(), map[string]any{"message": strings.Repeat("x", 5001)})
	m7ExpectValidationError(t, "reply too long", w, "message|must be at most 5000 characters")
	for _, tc := range []struct {
		label string
		body  any
	}{
		{"nil body", nil},
		{"empty body", ""},
		{"malformed json", "{"},
		{"array body", "[]"},
		{"unknown field", `{"message":"hi","extra":1}`},
		{"trailing tokens", `{"message":"hi"} {"x":1}`},
		{"wrong type", `{"message":123}`},
	} {
		w = m9AdminContactReplyDo(t, app, adminToken, msgID.String(), tc.body)
		m7ExpectInvalidBody(t, "reply invalid body "+tc.label, w)
	}
	if got := len(m8AuditRows(t, app, "contact.reply")); got != 0 {
		t.Errorf("audit rows after reply validation = %d, want 0", got)
	}
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(notify.TemplateContactReply)); got != 0 {
		t.Errorf("reply emails after validation = %d, want 0", got)
	}
	row := m9ContactByID(t, app, msgID)
	m6AssertString(t, "status after validation", row.Status, "new")
	if row.RepliedAt != nil || row.RepliedByUserID != nil {
		t.Errorf("reply validation set replied metadata: by=%v at=%v", row.RepliedByUserID, row.RepliedAt)
	}

	// Unknown/malformed ids return 404; validation precedes id lookup.
	w = m9AdminContactReplyDo(t, app, adminToken, "not-a-uuid", map[string]any{"message": "Hello"})
	m7ExpectError(t, "reply malformed id", w, http.StatusNotFound, response.CodeNotFound, "contact message not found")
	w = m9AdminContactReplyDo(t, app, adminToken, uuid.NewString(), map[string]any{"message": "Hello"})
	m7ExpectError(t, "reply unknown id", w, http.StatusNotFound, response.CodeNotFound, "contact message not found")
	w = m9AdminContactReplyDo(t, app, adminToken, uuid.NewString(), map[string]any{"message": "   "})
	m7ExpectValidationError(t, "reply validation before id lookup", w, "message|is required")

	// Successful reply trims, persists replied metadata, audits and emails.
	before := time.Now().UTC()
	w = m9AdminContactReplyDo(t, app, adminToken, msgID.String(), map[string]any{"message": "  Thanks, refund issued.  "})
	after := time.Now().UTC()
	msg := m9DecodeContactMessageOK(t, "reply success", w)
	replyText := "Thanks, refund issued."
	m6AssertString(t, "reply id", msg.ID, msgID.String())
	m6AssertString(t, "reply status", msg.Status, "replied")
	m6AssertStringPtr(t, "reply adminNote", msg.AdminNote, nil)
	m6AssertStringPtr(t, "reply userId", msg.UserID, nil)
	if msg.RepliedAt == nil {
		t.Fatalf("reply repliedAt = null, want timestamp")
	}
	m7AssertTimeWithin(t, "reply repliedAt", *msg.RepliedAt, before, after.Sub(before)+time.Second)
	m6AssertString(t, "reply createdAt", msg.CreatedAt, base.Format(time.RFC3339))
	updatedAt := m7ParseTime(t, "reply updatedAt", msg.UpdatedAt)
	if updatedAt.Before(before.Add(-time.Second)) {
		t.Errorf("reply updatedAt = %s, want near %s", updatedAt, before)
	}

	row = m9ContactByID(t, app, msgID)
	m6AssertString(t, "db status after reply", row.Status, "replied")
	if row.RepliedByUserID == nil || *row.RepliedByUserID != adminID {
		t.Errorf("db replied_by_user_id = %v, want %s", row.RepliedByUserID, adminID)
	}
	if row.RepliedAt == nil {
		t.Fatalf("db replied_at = NULL, want timestamp")
	}
	m3TimeWithin(t, *row.RepliedAt, before, after.Sub(before)+time.Second, "db replied_at")

	audits := m8AuditRows(t, app, "contact.reply")
	if len(audits) != 1 {
		t.Fatalf("reply audit rows = %d, want 1", len(audits))
	}
	audit := audits[0]
	if audit.ActorUserID == nil || *audit.ActorUserID != adminID {
		t.Errorf("reply audit actor = %v, want %s", audit.ActorUserID, adminID)
	}
	if audit.EntityType == nil || *audit.EntityType != "contact_message" || audit.EntityID == nil || *audit.EntityID != msgID.String() {
		t.Errorf("reply audit entity = %v/%v, want contact_message/%s", audit.EntityType, audit.EntityID, msgID)
	}
	if audit.Metadata["from"] != "new" || audit.Metadata["to"] != "replied" || audit.Metadata["replyChars"] != float64(len(replyText)) {
		t.Errorf("reply audit metadata = %v", audit.Metadata)
	}

	msgs := app.notifier.WaitTemplate(t, notify.TemplateContactReply, 1)
	replyMsg := msgs[0]
	m6AssertString(t, "reply email to", replyMsg.To, "ada@example.com")
	m6AssertString(t, "reply email name", replyMsg.FullName, "Ada Lovelace")
	m6AssertString(t, "reply email subject", replyMsg.Contact.Subject, "Order support")
	m6AssertString(t, "reply email message", replyMsg.Contact.Message, "Cold pizza")
	m6AssertString(t, "reply email reply", replyMsg.Contact.Reply, replyText)

	// A second reply is allowed from replied and audits the previous status.
	w = m9AdminContactReplyDo(t, app, adminToken, msgID.String(), map[string]any{"message": "Follow-up"})
	msg = m9DecodeContactMessageOK(t, "second reply", w)
	m6AssertString(t, "second reply status", msg.Status, "replied")
	audits = m8AuditRows(t, app, "contact.reply")
	if len(audits) != 2 {
		t.Fatalf("reply audit rows after second reply = %d, want 2", len(audits))
	}
	if audits[1].Metadata["from"] != "replied" || audits[1].Metadata["to"] != "replied" || audits[1].Metadata["replyChars"] != float64(len("Follow-up")) {
		t.Errorf("second reply audit metadata = %v", audits[1].Metadata)
	}
	app.notifier.WaitTemplate(t, notify.TemplateContactReply, 2)

	// Multibyte 5000-rune reply boundary.
	msg2 := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Grace Hopper", Email: "grace@example.com", Subject: "Feedback",
		Message: "Lovely meal", Status: "new",
	})
	maxReply := strings.Repeat("é", 5000)
	w = m9AdminContactReplyDo(t, app, adminToken, msg2.String(), map[string]any{"message": maxReply})
	msg = m9DecodeContactMessageOK(t, "max length reply", w)
	m6AssertString(t, "max reply status", msg.Status, "replied")
	audits = m8AuditRows(t, app, "contact.reply")
	if len(audits) != 3 {
		t.Fatalf("reply audit rows after max reply = %d, want 3", len(audits))
	}
	if audits[2].EntityID == nil || *audits[2].EntityID != msg2.String() || audits[2].Metadata["replyChars"] != float64(5000) {
		t.Errorf("max reply audit = %+v", audits[2])
	}
	msgs = app.notifier.WaitTemplate(t, notify.TemplateContactReply, 3)
	m6AssertString(t, "max reply email body", msgs[2].Contact.Reply, maxReply)

	// Delivery failure still marks replied, audits and returns 200.
	msg3 := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Linus Torvalds", Email: "linus@example.com", Subject: "General enquiry",
		Message: "Opening hours?", Status: "new",
	})
	app.notifier.Fail(notify.TemplateContactReply, errors.New("smtp down"))
	failedReply := "Reply that fails"
	w = m9AdminContactReplyDo(t, app, adminToken, msg3.String(), map[string]any{"message": "  " + failedReply + "  "})
	msg = m9DecodeContactMessageOK(t, "reply with failing sender", w)
	m6AssertString(t, "failing sender reply status", msg.Status, "replied")
	if msg.RepliedAt == nil {
		t.Errorf("failing sender reply repliedAt = null, want timestamp")
	}
	row3 := m9ContactByID(t, app, msg3)
	m6AssertString(t, "failing sender db status", row3.Status, "replied")
	if row3.RepliedByUserID == nil || *row3.RepliedByUserID != adminID {
		t.Errorf("failing sender db replied_by_user_id = %v, want %s", row3.RepliedByUserID, adminID)
	}
	audits = m8AuditRows(t, app, "contact.reply")
	if len(audits) != 4 {
		t.Fatalf("reply audit rows after failing sender = %d, want 4", len(audits))
	}
	if audits[3].EntityID == nil || *audits[3].EntityID != msg3.String() ||
		audits[3].Metadata["from"] != "new" || audits[3].Metadata["to"] != "replied" ||
		audits[3].Metadata["replyChars"] != float64(len(failedReply)) {
		t.Errorf("failing sender reply audit = %+v", audits[3])
	}
	logs := m9WaitLogs(t, app, `"msg":"notification delivery failed"`, `"job":"contact_reply"`)
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(notify.TemplateContactReply)); got != 3 {
		t.Errorf("captured reply emails = %d, want 3", got)
	}
	for _, secret := range []string{"smtp down", "linus@example.com", failedReply, "Opening hours?"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs leaked %q: %s", secret, logs)
		}
	}
}

func TestM9AdminContactAuthGuards(t *testing.T) {
	app := m7NewApp(t)
	_, customerToken := m7NewUser(t, app, "m9-guard-customer@example.com")
	msgID := m9InsertContactMessage(t, app, m9ContactFixture{
		Name: "Ada Lovelace", Email: "ada@example.com", Subject: "Order support",
		Message: "Cold pizza", Status: "new",
	})

	routes := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"list", http.MethodGet, m9AdminContactPath, nil},
		{"detail", http.MethodGet, m9AdminContactPath + "/" + msgID.String(), nil},
		{"patch", http.MethodPatch, m9AdminContactPath + "/" + msgID.String(), map[string]any{"status": "read"}},
		{"reply", http.MethodPost, m9AdminContactPath + "/" + msgID.String() + "/reply", map[string]any{"message": "Hello"}},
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
			w := m7Do(t, app, route.method, route.path, "", route.body, caller.opts...)
			m7ExpectError(t, route.name+" "+caller.name, w, caller.status, caller.code, caller.message)
		}
	}

	row := m9ContactByID(t, app, msgID)
	m6AssertString(t, "guard status", row.Status, "new")
	m6AssertStringPtr(t, "guard adminNote", row.AdminNote, nil)
	if row.RepliedAt != nil || row.RepliedByUserID != nil {
		t.Errorf("guards mutated replied metadata: by=%v at=%v", row.RepliedByUserID, row.RepliedAt)
	}
	if got := tableCount(t, app.pool, "audit_logs"); got != 0 {
		t.Errorf("audit rows after guard checks = %d, want 0", got)
	}
	time.Sleep(100 * time.Millisecond)
	if got := len(app.notifier.MessagesByTemplate(notify.TemplateContactReply)); got != 0 {
		t.Errorf("reply emails after guard checks = %d, want 0", got)
	}
}
