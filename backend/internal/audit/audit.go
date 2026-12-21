// Package audit writes structured admin audit trail entries.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
)

// Audit action constants.
const (
	ActionOrderRefund              = "order.refund"
	ActionOrderPaymentStatusUpdate = "order.payment_status.update"
	ActionContactStatusUpdate      = "contact.status.update"
	ActionContactReply             = "contact.reply"
)

// Entry is one admin audit trail record. Metadata is marshaled to JSON when
// non-nil.
type Entry struct {
	ActorUserID *uuid.UUID
	Action      string
	EntityType  string
	EntityID    string
	Metadata    any
}

// Write inserts an audit log entry through q. Callers that need the write to
// be atomic with another change should pass queries bound to their transaction.
func Write(ctx context.Context, q *sqlc.Queries, entry Entry) error {
	metadata, err := encodeMetadata(entry.Metadata)
	if err != nil {
		return fmt.Errorf("audit: encode metadata: %w", err)
	}
	actor := uuid.NullUUID{}
	if entry.ActorUserID != nil {
		actor = uuid.NullUUID{UUID: *entry.ActorUserID, Valid: true}
	}
	if _, err := q.CreateAuditLog(ctx, sqlc.CreateAuditLogParams{
		ID:          newAuditID(),
		ActorUserID: actor,
		Action:      entry.Action,
		EntityType:  pgtype.Text{String: entry.EntityType, Valid: true},
		EntityID:    pgtype.Text{String: entry.EntityID, Valid: true},
		Metadata:    metadata,
		Ip:          nil,
	}); err != nil {
		return fmt.Errorf("audit: create log: %w", err)
	}
	return nil
}

func encodeMetadata(metadata any) ([]byte, error) {
	if metadata == nil {
		return nil, nil
	}
	return json.Marshal(metadata)
}

func newAuditID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}
