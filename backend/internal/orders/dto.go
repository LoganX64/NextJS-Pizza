package orders

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
)

// ToppingSnapshotDTO is the frozen topping snapshot shape on an order item.
// It matches pricing.ToppingSnapshot exactly.
type ToppingSnapshotDTO = pricing.ToppingSnapshot

// AddressSnapshot is the delivery address frozen onto an order at checkout.
type AddressSnapshot struct {
	RecipientName string  `json:"recipientName"`
	Phone         string  `json:"phone"`
	Line1         string  `json:"line1"`
	Line2         *string `json:"line2"`
	City          string  `json:"city"`
	State         string  `json:"state"`
	PostalCode    string  `json:"postalCode"`
	Country       string  `json:"country"`
}

// OrderItem is one immutable order line with its product/option/topping
// snapshots. Size and Crust are the human-readable snapshot labels frozen at
// checkout (for example "Medium"/"Thin"), not the internal slugs.
type OrderItem struct {
	ID             string                    `json:"id"`
	ProductID      *string                   `json:"productId"`
	ProductSlug    string                    `json:"productSlug"`
	Name           string                    `json:"name"`
	ImageURL       string                    `json:"imageUrl"`
	CategoryType   string                    `json:"categoryType"`
	IsVeg          *bool                     `json:"isVeg"`
	Size           *string                   `json:"size"`
	Crust          *string                   `json:"crust"`
	Toppings       []pricing.ToppingSnapshot `json:"toppings"`
	BasePricePaise int64                     `json:"basePricePaise"`
	UnitPricePaise int64                     `json:"unitPricePaise"`
	Quantity       int                       `json:"quantity"`
	LineTotalPaise int64                     `json:"lineTotalPaise"`
}

// OrderStatusHistory is one audited status change (or the initial placement
// row, whose fromStatus is null).
type OrderStatusHistory struct {
	ID              string  `json:"id"`
	FromStatus      *string `json:"fromStatus"`
	ToStatus        string  `json:"toStatus"`
	Note            *string `json:"note"`
	ChangedByUserID *string `json:"changedByUserId"`
	CreatedAt       string  `json:"createdAt"`
}

// TrackingStep is one UI tracking step. CompletedAt is set only for done
// steps; active and pending steps always emit null.
type TrackingStep struct {
	Key         string  `json:"key"`
	Label       string  `json:"label"`
	State       string  `json:"state"`
	CompletedAt *string `json:"completedAt"`
}

// Order is the full order detail response (OpenAPI Order schema).
type Order struct {
	ID                  string               `json:"id"`
	OrderNumber         string               `json:"orderNumber"`
	UserID              string               `json:"userId"`
	Status              string               `json:"status"`
	PaymentStatus       string               `json:"paymentStatus"`
	PaymentMethod       string               `json:"paymentMethod"`
	Items               []OrderItem          `json:"items"`
	Address             AddressSnapshot      `json:"address"`
	SubtotalPaise       int64                `json:"subtotalPaise"`
	DeliveryFeePaise    int64                `json:"deliveryFeePaise"`
	DiscountPaise       int64                `json:"discountPaise"`
	TaxPaise            int64                `json:"taxPaise"`
	TotalPaise          int64                `json:"totalPaise"`
	Currency            string               `json:"currency"`
	SpecialInstructions *string              `json:"specialInstructions"`
	PlacedAt            *string              `json:"placedAt"`
	ConfirmedAt         *string              `json:"confirmedAt"`
	EstimatedDeliveryAt *string              `json:"estimatedDeliveryAt"`
	DeliveredAt         *string              `json:"deliveredAt"`
	CancelledAt         *string              `json:"cancelledAt"`
	CancellationReason  *string              `json:"cancellationReason"`
	StatusHistory       []OrderStatusHistory `json:"statusHistory"`
	TrackingSteps       []TrackingStep       `json:"trackingSteps"`
	CreatedAt           string               `json:"createdAt"`
	UpdatedAt           string               `json:"updatedAt"`
}

// OrderSummary is one row of the customer order history list.
type OrderSummary struct {
	ID              string   `json:"id"`
	OrderNumber     string   `json:"orderNumber"`
	Status          string   `json:"status"`
	PaymentStatus   string   `json:"paymentStatus"`
	PlacedAt        *string  `json:"placedAt"`
	DeliveredAt     *string  `json:"deliveredAt"`
	ItemsPreview    []string `json:"itemsPreview"`
	ExtraCount      int      `json:"extraCount"`
	ItemCount       int      `json:"itemCount"`
	TotalPaise      int64    `json:"totalPaise"`
	Currency        string   `json:"currency"`
	PrimaryImageUrl *string  `json:"primaryImageUrl"`
	CreatedAt       string   `json:"createdAt"`
}

// Payment is the payment record returned on checkout replay/creation.
type Payment struct {
	ID                string  `json:"id"`
	OrderID           string  `json:"orderId"`
	Provider          string  `json:"provider"`
	ProviderOrderID   *string `json:"providerOrderId"`
	ProviderPaymentID *string `json:"providerPaymentId"`
	AmountPaise       int64   `json:"amountPaise"`
	Currency          string  `json:"currency"`
	Status            string  `json:"status"`
	Method            *string `json:"method"`
	FailureReason     *string `json:"failureReason"`
	CreatedAt         string  `json:"createdAt"`
}

// Tracking is the tracking timeline response.
type Tracking struct {
	OrderNumber         string               `json:"orderNumber"`
	Status              string               `json:"status"`
	StatusLabel         string               `json:"statusLabel"`
	EstimatedDeliveryAt *string              `json:"estimatedDeliveryAt"`
	Steps               []TrackingStep       `json:"steps"`
	History             []OrderStatusHistory `json:"history"`
}

// CheckoutResult is the data payload of POST /orders.
type CheckoutResult struct {
	Order   Order   `json:"order"`
	Payment Payment `json:"payment"`
}

// PageMeta is the pagination metadata of the order list.
type PageMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"totalPages"`
}

// OrderList is the service result for GET /orders.
type OrderList struct {
	Items []OrderSummary
	Meta  PageMeta
}

// Tracking step keys, labels and states.
const (
	TrackingKeyOrderPlaced = "order_placed"
	TrackingKeyPreparing   = "preparing"
	TrackingKeyOnTheWay    = "on_the_way"
	TrackingKeyDelivered   = "delivered"

	TrackingStateDone    = "done"
	TrackingStateActive  = "active"
	TrackingStatePending = "pending"
)

// TrackingTimes is the pure input to the UI tracking-step mapper. PreparingAt,
// OutForDeliveryAt and DeliveredHistoryAt come from the first matching status
// history rows in chronological order.
type TrackingTimes struct {
	Status             OrderStatus
	PlacedAt           *time.Time
	ConfirmedAt        *time.Time
	CreatedAt          time.Time
	DeliveredAt        *time.Time
	PreparingAt        *time.Time
	OutForDeliveryAt   *time.Time
	DeliveredHistoryAt *time.Time
}

// TrackingMapping is the pure output of the UI tracking-step mapper.
type TrackingMapping struct {
	StatusLabel string
	Steps       []TrackingStep
}

// BuildTrackingMapping maps an order status and its stored timestamps to the
// four UI tracking steps (order_placed, preparing, on_the_way, delivered) and
// the status label. Only done steps carry completedAt; active and pending
// steps always emit null. The stored ETA is not part of this mapping and is
// never recalculated here.
func BuildTrackingMapping(in TrackingTimes) TrackingMapping {
	steps := []TrackingStep{
		{Key: TrackingKeyOrderPlaced, Label: "Order Placed", State: TrackingStatePending},
		{Key: TrackingKeyPreparing, Label: "Preparing", State: TrackingStatePending},
		{Key: TrackingKeyOnTheWay, Label: "On the Way", State: TrackingStatePending},
		{Key: TrackingKeyDelivered, Label: "Delivered", State: TrackingStatePending},
	}

	label := "Pending Payment"
	switch in.Status {
	case StatusPendingPayment:
		label = "Pending Payment"
	case StatusPlaced, StatusConfirmed:
		label = "Order Placed"
		steps[0].State = TrackingStateActive
	case StatusPreparing:
		label = "Preparing"
		steps[0].State = TrackingStateDone
		steps[1].State = TrackingStateActive
	case StatusOutForDelivery:
		label = "On the Way"
		steps[0].State = TrackingStateDone
		steps[1].State = TrackingStateDone
		steps[2].State = TrackingStateActive
	case StatusDelivered:
		label = "Delivered"
		steps[0].State = TrackingStateDone
		steps[1].State = TrackingStateDone
		steps[2].State = TrackingStateDone
		steps[3].State = TrackingStateDone
	case StatusCancelled:
		label = "Cancelled" //nolint:misspell // API contract uses British spelling
		if in.PlacedAt != nil {
			steps[0].State = TrackingStateDone
		}
	}

	if steps[0].State == TrackingStateDone {
		steps[0].CompletedAt = formatTimePointer(in.PlacedAt)
	}
	if steps[1].State == TrackingStateDone {
		at := in.PreparingAt
		if at == nil {
			at = in.ConfirmedAt
		}
		steps[1].CompletedAt = formatTimePointer(at)
	}
	if steps[2].State == TrackingStateDone {
		steps[2].CompletedAt = formatTimePointer(in.OutForDeliveryAt)
	}
	if steps[3].State == TrackingStateDone {
		at := in.DeliveredAt
		if at == nil {
			at = in.DeliveredHistoryAt
		}
		steps[3].CompletedAt = formatTimePointer(at)
	}
	return TrackingMapping{StatusLabel: label, Steps: steps}
}

func trackingTimesFromRows(row sqlc.Order, history []sqlc.OrderStatusHistory) TrackingTimes {
	in := TrackingTimes{
		Status:      OrderStatus(row.Status),
		PlacedAt:    timePointer(row.PlacedAt),
		ConfirmedAt: timePointer(row.ConfirmedAt),
		CreatedAt:   row.CreatedAt.Time,
		DeliveredAt: timePointer(row.DeliveredAt),
	}
	for _, h := range history {
		at := h.CreatedAt.Time
		switch h.ToStatus {
		case string(StatusPreparing):
			if in.PreparingAt == nil {
				value := at
				in.PreparingAt = &value
			}
		case string(StatusOutForDelivery):
			if in.OutForDeliveryAt == nil {
				value := at
				in.OutForDeliveryAt = &value
			}
		case string(StatusDelivered):
			if in.DeliveredHistoryAt == nil {
				value := at
				in.DeliveredHistoryAt = &value
			}
		}
	}
	return in
}

func trackingFromRows(row sqlc.Order, history []sqlc.OrderStatusHistory) Tracking {
	mapping := BuildTrackingMapping(trackingTimesFromRows(row, history))
	historyDTOs := make([]OrderStatusHistory, 0, len(history))
	for _, h := range history {
		historyDTOs = append(historyDTOs, orderStatusHistoryFromRow(h))
	}
	return Tracking{
		OrderNumber:         row.OrderNumber,
		Status:              row.Status,
		StatusLabel:         mapping.StatusLabel,
		EstimatedDeliveryAt: formatTimestamptzPointer(row.EstimatedDeliveryAt),
		Steps:               mapping.Steps,
		History:             historyDTOs,
	}
}

// orderDTOFromRows builds the full Order DTO from persisted rows.
func orderDTOFromRows(row sqlc.Order, items []sqlc.OrderItem, history []sqlc.OrderStatusHistory) (Order, error) {
	address, err := addressSnapshotFromJSON(row.AddressSnapshot)
	if err != nil {
		return Order{}, err
	}
	itemDTOs := make([]OrderItem, 0, len(items))
	for _, item := range items {
		dto, err := orderItemFromRow(item)
		if err != nil {
			return Order{}, err
		}
		itemDTOs = append(itemDTOs, dto)
	}
	historyDTOs := make([]OrderStatusHistory, 0, len(history))
	for _, h := range history {
		historyDTOs = append(historyDTOs, orderStatusHistoryFromRow(h))
	}
	mapping := BuildTrackingMapping(trackingTimesFromRows(row, history))
	return Order{
		ID:                  row.ID.String(),
		OrderNumber:         row.OrderNumber,
		UserID:              row.UserID.String(),
		Status:              row.Status,
		PaymentStatus:       row.PaymentStatus,
		PaymentMethod:       row.PaymentMethod,
		Items:               itemDTOs,
		Address:             address,
		SubtotalPaise:       row.SubtotalPaise,
		DeliveryFeePaise:    row.DeliveryFeePaise,
		DiscountPaise:       row.DiscountPaise,
		TaxPaise:            row.TaxPaise,
		TotalPaise:          row.TotalPaise,
		Currency:            row.Currency,
		SpecialInstructions: textPointer(row.SpecialInstructions),
		PlacedAt:            formatTimestamptzPointer(row.PlacedAt),
		ConfirmedAt:         formatTimestamptzPointer(row.ConfirmedAt),
		EstimatedDeliveryAt: formatTimestamptzPointer(row.EstimatedDeliveryAt),
		DeliveredAt:         formatTimestamptzPointer(row.DeliveredAt),
		CancelledAt:         formatTimestamptzPointer(row.CancelledAt),
		CancellationReason:  textPointer(row.CancellationReason),
		StatusHistory:       historyDTOs,
		TrackingSteps:       mapping.Steps,
		CreatedAt:           formatTimestamptz(row.CreatedAt),
		UpdatedAt:           formatTimestamptz(row.UpdatedAt),
	}, nil
}

func orderItemFromRow(row sqlc.OrderItem) (OrderItem, error) {
	toppings, err := parseToppingsSnapshot(row.ToppingsSnapshot)
	if err != nil {
		return OrderItem{}, err
	}
	// size and crust are the human-readable labels frozen onto the order item
	// at checkout; fall back to the stored slug only when no label exists.
	size := textPointer(row.SizeLabel)
	if size == nil {
		size = textPointer(row.SizeSlug)
	}
	crust := textPointer(row.CrustLabel)
	if crust == nil {
		crust = textPointer(row.CrustSlug)
	}
	return OrderItem{
		ID:             row.ID.String(),
		ProductID:      nullableUUIDPointer(row.ProductID),
		ProductSlug:    row.ProductSlug,
		Name:           row.NameSnapshot,
		ImageURL:       row.ImageSnapshot,
		CategoryType:   row.CategorySnapshot,
		IsVeg:          boolPointer(row.IsVegSnapshot),
		Size:           size,
		Crust:          crust,
		Toppings:       toppings,
		BasePricePaise: row.BasePricePaise,
		UnitPricePaise: row.UnitPricePaise,
		Quantity:       int(row.Quantity),
		LineTotalPaise: row.LineTotalPaise,
	}, nil
}

func orderStatusHistoryFromRow(row sqlc.OrderStatusHistory) OrderStatusHistory {
	var changedBy *string
	if row.ChangedByUserID.Valid {
		value := row.ChangedByUserID.UUID.String()
		changedBy = &value
	}
	return OrderStatusHistory{
		ID:              row.ID.String(),
		FromStatus:      textPointer(row.FromStatus),
		ToStatus:        row.ToStatus,
		Note:            textPointer(row.Note),
		ChangedByUserID: changedBy,
		CreatedAt:       formatTimestamptz(row.CreatedAt),
	}
}

// PaymentFromRow converts a persisted payment row into its API DTO.
func PaymentFromRow(row sqlc.Payment) Payment {
	return paymentDTOFromRow(row)
}

func paymentDTOFromRow(row sqlc.Payment) Payment {
	return Payment{
		ID:                row.ID.String(),
		OrderID:           row.OrderID.String(),
		Provider:          row.Provider,
		ProviderOrderID:   textPointer(row.ProviderOrderID),
		ProviderPaymentID: textPointer(row.ProviderPaymentID),
		AmountPaise:       row.AmountPaise,
		Currency:          row.Currency,
		Status:            row.Status,
		Method:            textPointer(row.Method),
		FailureReason:     textPointer(row.FailureReason),
		CreatedAt:         formatTimestamptz(row.CreatedAt),
	}
}

// OrderSummaryFromRow converts a persisted order row and its items into the
// list-summary DTO shared by customer and admin order lists.
func OrderSummaryFromRow(row sqlc.Order, items []sqlc.OrderItem) OrderSummary {
	return orderSummaryFromRow(row, items)
}

func orderSummaryFromRow(row sqlc.Order, items []sqlc.OrderItem) OrderSummary {
	preview := make([]string, 0, 2)
	for i, item := range items {
		if i >= 2 {
			break
		}
		preview = append(preview, fmt.Sprintf("%s × %d", item.NameSnapshot, item.Quantity))
	}
	extraCount := 0
	if len(items) > 2 {
		extraCount = len(items) - 2
	}
	itemCount := 0
	for _, item := range items {
		itemCount += int(item.Quantity)
	}
	var primaryImage *string
	if len(items) > 0 && items[0].ImageSnapshot != "" {
		value := items[0].ImageSnapshot
		primaryImage = &value
	}
	return OrderSummary{
		ID:              row.ID.String(),
		OrderNumber:     row.OrderNumber,
		Status:          row.Status,
		PaymentStatus:   row.PaymentStatus,
		PlacedAt:        formatTimestamptzPointer(row.PlacedAt),
		DeliveredAt:     formatTimestamptzPointer(row.DeliveredAt),
		ItemsPreview:    preview,
		ExtraCount:      extraCount,
		ItemCount:       itemCount,
		TotalPaise:      row.TotalPaise,
		Currency:        row.Currency,
		PrimaryImageUrl: primaryImage,
		CreatedAt:       formatTimestamptz(row.CreatedAt),
	}
}

func addressSnapshotFromJSON(raw []byte) (AddressSnapshot, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return AddressSnapshot{}, errors.New("orders: empty address snapshot")
	}
	var address AddressSnapshot
	if err := json.Unmarshal(raw, &address); err != nil {
		return AddressSnapshot{}, err
	}
	return address, nil
}

func parseToppingsSnapshot(raw []byte) ([]pricing.ToppingSnapshot, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return make([]pricing.ToppingSnapshot, 0), nil
	}
	var toppings []pricing.ToppingSnapshot
	if err := json.Unmarshal(raw, &toppings); err != nil {
		return nil, err
	}
	if toppings == nil {
		toppings = make([]pricing.ToppingSnapshot, 0)
	}
	return toppings, nil
}

// --- Conversion helpers -----------------------------------------------------

func formatTimePointer(t *time.Time) *string {
	if t == nil {
		return nil
	}
	value := t.UTC().Format(time.RFC3339)
	return &value
}

func formatTimestamptz(v pgtype.Timestamptz) string {
	return v.Time.UTC().Format(time.RFC3339)
}

func formatTimestamptzPointer(v pgtype.Timestamptz) *string {
	if !v.Valid {
		return nil
	}
	value := v.Time.UTC().Format(time.RFC3339)
	return &value
}

func timePointer(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	value := v.Time.UTC()
	return &value
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	value := v.String
	return &value
}

func boolPointer(v pgtype.Bool) *bool {
	if !v.Valid {
		return nil
	}
	value := v.Bool
	return &value
}

func textValue(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func nullableUUIDPointer(v uuid.NullUUID) *string {
	if !v.Valid {
		return nil
	}
	value := v.UUID.String()
	return &value
}
