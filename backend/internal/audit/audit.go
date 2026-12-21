// Package audit writes structured admin audit trail entries.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
)

// Audit action constants.
const (
	ActionOrderRefund              = "order.refund"
	ActionOrderPaymentStatusUpdate = "order.payment_status.update"
	ActionOrderStatusUpdate        = "order.status.update"
	ActionUserUpdate               = "user.update"
	ActionContactStatusUpdate      = "contact.status.update"
	ActionContactReply             = "contact.reply"
	ActionCategoryCreate           = "category.create"
	ActionCategoryUpdate           = "category.update"
	ActionCategoryDelete           = "category.delete"
	ActionCategoryProductsUpdate   = "category.products.update"
	ActionProductCreate            = "product.create"
	ActionProductUpdate            = "product.update"
	ActionProductDelete            = "product.delete"
	ActionProductAvailability      = "product.availability.update"
	ActionProductToppingsUpdate    = "product.toppings.update"
	ActionToppingCreate            = "topping.create"
	ActionToppingUpdate            = "topping.update"
	ActionToppingDelete            = "topping.delete"
	ActionPricingOptionsUpdate     = "pricing_options.update"
	ActionSettingsUpdate           = "settings.update"
	ActionOpeningHoursUpdate       = "opening_hours.update"
)

type clientIPContextKey struct{}

// WithClientIP stores the request client IP in ctx so audit writes can record
// it without every service threading the value through its own signature.
func WithClientIP(ctx context.Context, ip netip.Addr) context.Context {
	if !ip.IsValid() {
		return ctx
	}
	return context.WithValue(ctx, clientIPContextKey{}, ip)
}

func clientIPFromContext(ctx context.Context) *netip.Addr {
	if ctx == nil {
		return nil
	}
	ip, ok := ctx.Value(clientIPContextKey{}).(netip.Addr)
	if !ok || !ip.IsValid() {
		return nil
	}
	return &ip
}

// Entry is one admin audit trail record. Metadata is marshaled to JSON when
// non-nil. When IP is nil the client IP stored in ctx (if any) is recorded.
type Entry struct {
	ActorUserID *uuid.UUID
	Action      string
	EntityType  string
	EntityID    string
	Metadata    any
	IP          *netip.Addr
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
	ip := entry.IP
	if ip == nil {
		ip = clientIPFromContext(ctx)
	}
	var storedIP *netip.Addr
	if ip != nil && ip.IsValid() {
		value := *ip
		storedIP = &value
	}
	if _, err := q.CreateAuditLog(ctx, sqlc.CreateAuditLogParams{
		ID:          newAuditID(),
		ActorUserID: actor,
		Action:      entry.Action,
		EntityType:  pgtype.Text{String: entry.EntityType, Valid: entry.EntityType != ""},
		EntityID:    pgtype.Text{String: entry.EntityID, Valid: entry.EntityID != ""},
		Metadata:    metadata,
		Ip:          storedIP,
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
