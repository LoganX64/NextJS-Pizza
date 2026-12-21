package admin

import (
	"bytes"
	"encoding/json"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
)

// TopProduct is one dashboard top-product aggregate.
type TopProduct struct {
	ProductID    *string `json:"productId"`
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	Quantity     int     `json:"quantity"`
	RevenuePaise int64   `json:"revenuePaise"`
}

// DashboardStats is the payload of GET /api/v1/admin/dashboard/stats.
type DashboardStats struct {
	Range                  string         `json:"range"`
	OrdersCount            int            `json:"ordersCount"`
	RevenuePaise           int64          `json:"revenuePaise"`
	AverageOrderValuePaise int64          `json:"averageOrderValuePaise"`
	StatusCounts           map[string]int `json:"statusCounts"`
	PaymentStatusCounts    map[string]int `json:"paymentStatusCounts"`
	TopProducts            []TopProduct   `json:"topProducts"`
	NewContactMessages     int            `json:"newContactMessages"`
}

// AdminOrderCustomer is the customer contact block attached to admin order
// payloads. Customer order schemas stay unchanged.
type AdminOrderCustomer struct {
	ID       string  `json:"id"`
	FullName string  `json:"fullName"`
	Email    string  `json:"email"`
	Phone    *string `json:"phone"`
}

// AdminOrderSummary is one row of GET /api/v1/admin/orders.
type AdminOrderSummary struct {
	orders.OrderSummary
	Customer AdminOrderCustomer `json:"customer"`
}

// AdminOrderDetail is the payload of GET /api/v1/admin/orders/{id}.
type AdminOrderDetail struct {
	orders.Order
	Customer AdminOrderCustomer `json:"customer"`
	Payments []orders.Payment   `json:"payments"`
}

// OrderStatusUpdateRequest is the body of PATCH
// /api/v1/admin/orders/{id}/status.
type OrderStatusUpdateRequest struct {
	Status string  `json:"status"`
	Note   *string `json:"note"`
}

// AdminOrderFilters are the raw filters for GET /api/v1/admin/orders.
type AdminOrderFilters struct {
	Status        string
	PaymentStatus string
	Q             string
	FromDate      string
	ToDate        string
	Page          int
	Limit         int
}

// AuditLog is one admin audit trail row.
type AuditLog struct {
	ID          string          `json:"id"`
	ActorUserID *string         `json:"actorUserId"`
	Action      string          `json:"action"`
	EntityType  *string         `json:"entityType"`
	EntityID    *string         `json:"entityId"`
	Metadata    json.RawMessage `json:"metadata"`
	IP          *string         `json:"ip"`
	CreatedAt   string          `json:"createdAt"`
}

// AuditLogFilters are the raw filters for GET /api/v1/admin/audit-logs.
type AuditLogFilters struct {
	ActorUserID string
	Action      string
	EntityType  string
	FromDate    string
	ToDate      string
	Page        int
	Limit       int
}

// AdminUser is a user account with administrative order aggregates.
type AdminUser struct {
	auth.UserDTO
	IsBlocked          bool  `json:"isBlocked"`
	OrderCount         int   `json:"orderCount"`
	LifetimeValuePaise int64 `json:"lifetimeValuePaise"`
}

// AdminUserDetail adds addresses and recent paid orders.
type AdminUserDetail struct {
	AdminUser
	AddressesCount int                   `json:"addressesCount"`
	RecentOrders   []orders.OrderSummary `json:"recentOrders"`
}

// AdminUserFilters are the raw filters for GET /api/v1/admin/users.
type AdminUserFilters struct {
	Q         string
	Role      string
	IsBlocked *bool
	Page      int
	Limit     int
}

// optionalField distinguishes an omitted JSON field from an explicit null or
// value in partial update bodies.
type optionalField[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON records presence and nullability before decoding the value.
func (o *optionalField[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	var value T
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return err
	}
	o.Value = value
	return nil
}

// AdminUserUpdateRequest is the strict partial body of
// PATCH /api/v1/admin/users/{id}. At least one field is required.
type AdminUserUpdateRequest struct {
	Role      optionalField[string] `json:"role"`
	IsBlocked optionalField[bool]   `json:"isBlocked"`
}
