package tests

import (
	"context"
	"testing"
)

func TestM2ContactAuditSchemaConstraints(t *testing.T) {
	_, pool := m2Setup(t)

	userID := insertTestUser(t, pool, "contact@example.com", "customer")

	const contactSQL = `INSERT INTO contact_messages (id, user_id, name, email, subject, message) VALUES ($1, $2, $3, $4, $5, $6)`
	contactID := newUUID(t)
	mustExec(t, pool, contactSQL, contactID, userID, "Customer", "Person@Example.com", "Order support", "Where is my order?")

	var status, email string
	if err := pool.QueryRow(context.Background(), `SELECT status, email FROM contact_messages WHERE id = $1`, contactID).Scan(&status, &email); err != nil {
		t.Fatalf("read contact defaults: %v", err)
	}
	if status != "new" || email != "Person@Example.com" {
		t.Errorf("contact defaults: status=%q email=%q", status, email)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM contact_messages WHERE email = 'person@example.com'`); got != 1 {
		t.Errorf("citext contact email lookup = %d, want 1", got)
	}

	// Subject whitelist (case-sensitive canonical values) and status whitelist.
	expectPgError(t, pool, contactSQL, []any{newUUID(t), userID, "Customer", "a@example.com", "Spam", "Buy now"}, "23514")
	expectPgError(t, pool, `INSERT INTO contact_messages (id, name, email, subject, message, status) VALUES ($1, 'Anon', 'anon@example.com', 'Feedback', 'Nice', 'spam')`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `UPDATE contact_messages SET status = 'spam' WHERE id = $1`, []any{contactID}, "23514")

	validSubjects := []string{"General enquiry", "Order support", "Catering & events", "Feedback", "Partnership"}
	for _, subject := range validSubjects {
		mustExec(t, pool, contactSQL, newUUID(t), nil, "Anonymous", "anon@example.com", subject, "Message body")
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM contact_messages`); got != 1+int64(len(validSubjects)) {
		t.Errorf("contact_messages = %d, want %d", got, 1+len(validSubjects))
	}

	// Audit logs accept nullable actors and JSONB metadata.
	auditID := newUUID(t)
	mustExec(t, pool, `INSERT INTO audit_logs (id, actor_user_id, action, entity_type, entity_id, metadata) VALUES ($1, $2, 'order.note', 'order', $3, '{"note":"seeded"}'::jsonb)`, auditID, userID, "order-1")
	mustExec(t, pool, `INSERT INTO audit_logs (id, action) VALUES ($1, 'system.startup')`, newUUID(t))
	expectPgError(t, pool, `INSERT INTO audit_logs (id, actor_user_id, action) VALUES ($1, $2, 'bad.actor')`, []any{newUUID(t), newUUID(t)}, "23503")

	// Deleting the user keeps contact and audit rows, nulling their user references.
	mustExec(t, pool, `DELETE FROM users WHERE id = $1`, userID)
	if got := queryInt(t, pool, `SELECT count(*) FROM contact_messages WHERE id = $1 AND user_id IS NULL`, contactID); got != 1 {
		t.Errorf("contact message user_id was not set null on user delete")
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM audit_logs WHERE id = $1 AND actor_user_id IS NULL`, auditID); got != 1 {
		t.Errorf("audit actor_user_id was not set null on user delete")
	}
}
