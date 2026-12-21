package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/netip"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/audit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/refunds"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	defaultListLimit  = 20
	maxListLimit      = 100
	maxPostgresOffset = int64(1<<31 - 1)
	maxSearchLen      = 120
	maxActionLen      = 120
	maxEntityTypeLen  = 60
	maxNoteLen        = 500
	dateLayout        = "2006-01-02"
)

// kolkataLocation is the restaurant timezone used for every admin calendar-day
// boundary. The embedded time/tzdata import keeps lookups working regardless of
// host tzdata.
var kolkataLocation = loadKolkataLocation()

func loadKolkataLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return time.FixedZone("IST", 5*60*60+30*60)
	}
	return loc
}

// Service implements the M10 back-office read models and mutations.
type Service struct {
	cfg    *config.Config
	logger *slog.Logger
	pool   *pgxpool.Pool
	q      *sqlc.Queries
	now    func() time.Time
	gw     gateway.Gateway
	events orders.EventSink
}

// Option customizes optional admin service dependencies.
type Option func(*Service)

// WithClock overrides the clock used for dashboard ranges and refund calls.
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// WithGateway overrides the payment gateway used for admin cancellation
// refunds.
func WithGateway(gw gateway.Gateway) Option {
	return func(s *Service) {
		if gw != nil {
			s.gw = gw
		}
	}
}

// WithEventSink overrides the metadata-only event sink emitted after status
// transitions and refunds.
func WithEventSink(sink orders.EventSink) Option {
	return func(s *Service) {
		if sink != nil {
			s.events = sink
		}
	}
}

// NewService wires the admin service. A nil logger falls back to
// slog.Default; a nil database pool is an error.
func NewService(cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool, opts ...Option) (*Service, error) {
	if pool == nil {
		return nil, errors.New("admin: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		cfg:    cfg,
		logger: logger,
		pool:   pool,
		q:      sqlc.New(pool),
		now:    time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.events == nil {
		s.events = orders.NewLogEventSink(logger)
	}
	if s.gw == nil {
		s.gw = gateway.FromConfig(cfg)
	}
	return s, nil
}

// dbQuerier is the shared subset of pgxpool.Pool and pgx.Tx used by raw
// aggregate reads.
type dbQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// --- Dashboard (#55) --------------------------------------------------------

// DashboardStats returns the store metrics for the requested IST date range.
func (s *Service) DashboardStats(ctx context.Context, rawRange string) (DashboardStats, error) {
	rangeKey := strings.TrimSpace(rawRange)
	if rangeKey == "" {
		rangeKey = "today"
	}
	switch rangeKey {
	case "today", "7d", "30d":
	default:
		return DashboardStats{}, fieldValidationError("range", "must be one of today, 7d, 30d")
	}

	now := s.now().UTC()
	localNow := now.In(kolkataLocation)
	todayStartLocal := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, kolkataLocation)
	var startLocal time.Time
	switch rangeKey {
	case "today":
		startLocal = todayStartLocal
	case "7d":
		startLocal = todayStartLocal.AddDate(0, 0, -6)
	case "30d":
		startLocal = todayStartLocal.AddDate(0, 0, -29)
	}
	start := startLocal.UTC()

	var ordersCount int64
	var totalPaise int64
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*)::BIGINT, COALESCE(SUM(total_paise), 0)::BIGINT
		FROM orders
		WHERE status <> 'pending_payment'
		  AND placed_at >= $1 AND placed_at <= $2`, start, now).Scan(&ordersCount, &totalPaise); err != nil {
		return DashboardStats{}, s.internalError(ctx, "dashboard_totals", err)
	}

	var refundedPaise int64
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(r.amount_paise), 0)::BIGINT
		FROM refunds r
		JOIN orders o ON o.id = r.order_id
		WHERE r.status = 'processed'
		  AND o.status <> 'pending_payment'
		  AND o.placed_at >= $1 AND o.placed_at <= $2`, start, now).Scan(&refundedPaise); err != nil {
		return DashboardStats{}, s.internalError(ctx, "dashboard_refunds", err)
	}
	revenuePaise := totalPaise - refundedPaise
	var averageOrderValue int64
	if ordersCount > 0 {
		averageOrderValue = int64(math.Round(float64(revenuePaise) / float64(ordersCount)))
	}

	statusCounts := make(map[string]int)
	statusRows, err := s.pool.Query(ctx, `
		SELECT status, COUNT(*)::BIGINT
		FROM orders
		WHERE status <> 'pending_payment'
		  AND placed_at >= $1 AND placed_at <= $2
		GROUP BY status`, start, now)
	if err != nil {
		return DashboardStats{}, s.internalError(ctx, "dashboard_status_counts", err)
	}
	for statusRows.Next() {
		var status string
		var count int64
		if err := statusRows.Scan(&status, &count); err != nil {
			statusRows.Close()
			return DashboardStats{}, s.internalError(ctx, "dashboard_status_counts_scan", err)
		}
		statusCounts[status] = int(count)
	}
	if err := statusRows.Err(); err != nil {
		statusRows.Close()
		return DashboardStats{}, s.internalError(ctx, "dashboard_status_counts_rows", err)
	}
	statusRows.Close()

	paymentStatusCounts := make(map[string]int)
	paymentRows, err := s.pool.Query(ctx, `
		SELECT payment_status, COUNT(*)::BIGINT
		FROM orders
		WHERE status <> 'pending_payment'
		  AND placed_at >= $1 AND placed_at <= $2
		GROUP BY payment_status`, start, now)
	if err != nil {
		return DashboardStats{}, s.internalError(ctx, "dashboard_payment_counts", err)
	}
	for paymentRows.Next() {
		var status string
		var count int64
		if err := paymentRows.Scan(&status, &count); err != nil {
			paymentRows.Close()
			return DashboardStats{}, s.internalError(ctx, "dashboard_payment_counts_scan", err)
		}
		paymentStatusCounts[status] = int(count)
	}
	if err := paymentRows.Err(); err != nil {
		paymentRows.Close()
		return DashboardStats{}, s.internalError(ctx, "dashboard_payment_counts_rows", err)
	}
	paymentRows.Close()

	topProducts := make([]TopProduct, 0, 5)
	productRows, err := s.pool.Query(ctx, `
		SELECT p.id, oi.product_slug, oi.name_snapshot,
		       SUM(oi.quantity)::BIGINT, SUM(oi.line_total_paise)::BIGINT
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		LEFT JOIN products p ON p.slug = oi.product_slug AND p.name = oi.name_snapshot
		WHERE o.status NOT IN ('pending_payment', 'cancelled')
		  AND o.placed_at >= $1 AND o.placed_at <= $2
		GROUP BY p.id, oi.product_slug, oi.name_snapshot
		ORDER BY SUM(oi.quantity) DESC, SUM(oi.line_total_paise) DESC,
		         oi.name_snapshot ASC, oi.product_slug ASC
		LIMIT 5`, start, now)
	if err != nil {
		return DashboardStats{}, s.internalError(ctx, "dashboard_top_products", err)
	}
	for productRows.Next() {
		var (
			productID uuid.NullUUID
			slug      string
			name      string
			quantity  int64
			revenue   int64
		)
		if err := productRows.Scan(&productID, &slug, &name, &quantity, &revenue); err != nil {
			productRows.Close()
			return DashboardStats{}, s.internalError(ctx, "dashboard_top_products_scan", err)
		}
		var idPtr *string
		if productID.Valid {
			value := productID.UUID.String()
			idPtr = &value
		}
		topProducts = append(topProducts, TopProduct{
			ProductID:    idPtr,
			Slug:         slug,
			Name:         name,
			Quantity:     int(quantity),
			RevenuePaise: revenue,
		})
	}
	if err := productRows.Err(); err != nil {
		productRows.Close()
		return DashboardStats{}, s.internalError(ctx, "dashboard_top_products_rows", err)
	}
	productRows.Close()

	var newContactMessages int64
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*)::BIGINT FROM contact_messages WHERE status = 'new'`).Scan(&newContactMessages); err != nil {
		return DashboardStats{}, s.internalError(ctx, "dashboard_contact_messages", err)
	}

	return DashboardStats{
		Range:                  rangeKey,
		OrdersCount:            int(ordersCount),
		RevenuePaise:           revenuePaise,
		AverageOrderValuePaise: averageOrderValue,
		StatusCounts:           statusCounts,
		PaymentStatusCounts:    paymentStatusCounts,
		TopProducts:            topProducts,
		NewContactMessages:     int(newContactMessages),
	}, nil
}

// --- Admin orders (#56/#57/#58) ---------------------------------------------

type normalizedOrderFilters struct {
	status        pgtype.Text
	paymentStatus pgtype.Text
	q             pgtype.Text
	fromTs        pgtype.Timestamptz
	toTs          pgtype.Timestamptz
	page          int
	limit         int
}

func validateAdminOrderFilters(filters AdminOrderFilters) (normalizedOrderFilters, error) {
	var details []response.Detail
	out := normalizedOrderFilters{page: filters.Page, limit: filters.Limit}

	status := strings.TrimSpace(filters.Status)
	if status != "" && status != "all" {
		switch status {
		case "active", "pending_payment", "placed", "confirmed", "preparing", "out_for_delivery", "delivered", "cancelled":
			out.status = pgtype.Text{String: status, Valid: true}
		default:
			details = append(details, response.Detail{
				Field: "status",
				Issue: "must be one of all, active, pending_payment, placed, confirmed, preparing, out_for_delivery, delivered, cancelled",
			})
		}
	}

	paymentStatus := strings.TrimSpace(filters.PaymentStatus)
	if paymentStatus != "" {
		switch paymentStatus {
		case "pending", "authorized", "paid", "failed", "refunded", "partially_refunded":
			out.paymentStatus = pgtype.Text{String: paymentStatus, Valid: true}
		default:
			details = append(details, response.Detail{
				Field: "paymentStatus",
				Issue: "must be one of pending, authorized, paid, failed, refunded, partially_refunded",
			})
		}
	}

	q := strings.TrimSpace(filters.Q)
	if q != "" {
		switch {
		case utf8.RuneCountInString(q) < 2:
			details = append(details, response.Detail{Field: "q", Issue: "must be at least 2 characters"})
		case utf8.RuneCountInString(q) > maxSearchLen:
			details = append(details, response.Detail{Field: "q", Issue: "must be at most 120 characters"})
		default:
			out.q = pgtype.Text{String: q, Valid: true}
		}
	}

	fromRaw := strings.TrimSpace(filters.FromDate)
	toRaw := strings.TrimSpace(filters.ToDate)
	var fromDate, toDate time.Time
	var fromOK, toOK bool
	if fromRaw != "" {
		parsed, ok := parseDateOnly(fromRaw)
		if !ok {
			details = append(details, response.Detail{Field: "from", Issue: "must be a date (YYYY-MM-DD)"})
		} else {
			fromDate, fromOK = parsed, true
			out.fromTs = timestamptzValue(startOfDayIST(parsed))
		}
	}
	if toRaw != "" {
		parsed, ok := parseDateOnly(toRaw)
		if !ok {
			details = append(details, response.Detail{Field: "to", Issue: "must be a date (YYYY-MM-DD)"})
		} else {
			toDate, toOK = parsed, true
			out.toTs = timestamptzValue(startOfDayIST(parsed).AddDate(0, 0, 1))
		}
	}
	if fromOK && toOK && fromDate.After(toDate) {
		details = append(details, response.Detail{Field: "from", Issue: "must not be after to"})
	}

	if filters.Page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if filters.Limit < 1 || filters.Limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return normalizedOrderFilters{}, validationError(details...)
	}
	return out, nil
}

const adminOrderWhere = `
	o.status <> 'pending_payment'
	AND ($1::text IS NULL OR
	     ($1::text = 'active' AND o.status IN ('placed', 'confirmed', 'preparing', 'out_for_delivery'))
	     OR o.status = $1::text)
	AND ($2::text IS NULL OR o.payment_status = $2::text)
	AND ($3::text IS NULL OR
	     strpos(lower(o.order_number), lower($3::text)) > 0
	     OR strpos(lower(u.full_name), lower($3::text)) > 0
	     OR strpos(lower(u.email::text), lower($3::text)) > 0
	     OR strpos(lower(COALESCE(u.phone, '')), lower($3::text)) > 0)
	AND ($4::timestamptz IS NULL OR o.placed_at >= $4::timestamptz)
	AND ($5::timestamptz IS NULL OR o.placed_at < $5::timestamptz)`

// ListOrders returns one page of paid orders with customer summaries, newest
// first. Unpaid pending_payment orders never appear regardless of filters.
func (s *Service) ListOrders(ctx context.Context, filters AdminOrderFilters) ([]AdminOrderSummary, orders.PageMeta, error) {
	normalized, err := validateAdminOrderFilters(filters)
	if err != nil {
		return nil, orders.PageMeta{}, err
	}

	var total int64
	countSQL := `SELECT COUNT(*)::BIGINT FROM orders o JOIN users u ON u.id = o.user_id WHERE ` + adminOrderWhere
	if err := s.pool.QueryRow(ctx, countSQL,
		normalized.status, normalized.paymentStatus, normalized.q, normalized.fromTs, normalized.toTs,
	).Scan(&total); err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "admin_orders_count", err)
	}

	offset := pageOffset(normalized.page, normalized.limit)
	listSQL := `SELECT o.id, u.id, u.full_name, u.email::text, u.phone
		FROM orders o JOIN users u ON u.id = o.user_id
		WHERE ` + adminOrderWhere + `
		ORDER BY o.placed_at DESC NULLS LAST, o.id DESC
		LIMIT $6 OFFSET $7`
	rows, err := s.pool.Query(ctx, listSQL,
		normalized.status, normalized.paymentStatus, normalized.q, normalized.fromTs, normalized.toTs,
		int32(normalized.limit), offset,
	)
	if err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "admin_orders_list", err)
	}
	type orderListRow struct {
		id       uuid.UUID
		customer AdminOrderCustomer
	}
	collected := make([]orderListRow, 0, normalized.limit)
	for rows.Next() {
		var (
			orderID    uuid.UUID
			customerID uuid.UUID
			fullName   string
			email      string
			phone      pgtype.Text
		)
		if err := rows.Scan(&orderID, &customerID, &fullName, &email, &phone); err != nil {
			rows.Close()
			return nil, orders.PageMeta{}, s.internalError(ctx, "admin_orders_list_scan", err)
		}
		collected = append(collected, orderListRow{
			id: orderID,
			customer: AdminOrderCustomer{
				ID:       customerID.String(),
				FullName: fullName,
				Email:    email,
				Phone:    textPointer(phone),
			},
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, orders.PageMeta{}, s.internalError(ctx, "admin_orders_list_rows", err)
	}
	rows.Close()

	items := make([]AdminOrderSummary, 0, len(collected))
	for _, entry := range collected {
		row, err := s.q.GetOrderByID(ctx, entry.id)
		if err != nil {
			return nil, orders.PageMeta{}, s.internalError(ctx, "admin_orders_load_order", err)
		}
		orderItems, err := s.q.ListOrderItemsByOrder(ctx, entry.id)
		if err != nil {
			return nil, orders.PageMeta{}, s.internalError(ctx, "admin_orders_load_items", err)
		}
		items = append(items, AdminOrderSummary{
			OrderSummary: orders.OrderSummaryFromRow(row, orderItems),
			Customer:     entry.customer,
		})
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(normalized.limit) - 1) / int64(normalized.limit))
	}
	return items, orders.PageMeta{
		Page:       normalized.page,
		Limit:      normalized.limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

// GetOrder returns the full admin detail for one paid order. Malformed,
// unknown and unpaid pending_payment orders all return 404.
func (s *Service) GetOrder(ctx context.Context, idStr string) (AdminOrderDetail, error) {
	id, ok := parseUUIDParam(idStr)
	if !ok {
		return AdminOrderDetail{}, orderNotFoundError()
	}
	row, err := s.q.GetOrderByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminOrderDetail{}, orderNotFoundError()
		}
		return AdminOrderDetail{}, s.internalError(ctx, "admin_order_lookup", err)
	}
	if row.Status == string(orders.StatusPendingPayment) {
		return AdminOrderDetail{}, orderNotFoundError()
	}
	orderDTO, err := orders.LoadOrder(ctx, s.q, row)
	if err != nil {
		return AdminOrderDetail{}, s.internalError(ctx, "admin_order_load", err)
	}
	customer, err := loadOrderCustomer(ctx, s.pool, row.UserID)
	if err != nil {
		return AdminOrderDetail{}, s.internalError(ctx, "admin_order_customer", err)
	}
	paymentRows, err := s.q.ListPaymentsByOrder(ctx, row.ID)
	if err != nil {
		return AdminOrderDetail{}, s.internalError(ctx, "admin_order_payments", err)
	}
	payments := make([]orders.Payment, 0, len(paymentRows))
	for _, payment := range paymentRows {
		payments = append(payments, orders.PaymentFromRow(payment))
	}
	return AdminOrderDetail{
		Order:    orderDTO,
		Customer: customer,
		Payments: payments,
	}, nil
}

func loadOrderCustomer(ctx context.Context, db dbQuerier, userID uuid.UUID) (AdminOrderCustomer, error) {
	var (
		id       uuid.UUID
		fullName string
		email    string
		phone    pgtype.Text
	)
	if err := db.QueryRow(ctx,
		`SELECT id, full_name, email::text, phone FROM users WHERE id = $1`, userID,
	).Scan(&id, &fullName, &email, &phone); err != nil {
		return AdminOrderCustomer{}, err
	}
	return AdminOrderCustomer{
		ID:       id.String(),
		FullName: fullName,
		Email:    email,
		Phone:    textPointer(phone),
	}, nil
}

// UpdateOrderStatus advances one paid order through the shared status state
// machine, issuing an immediate full refund when cancelling before preparation.
func (s *Service) UpdateOrderStatus(ctx context.Context, adminID uuid.UUID, idStr string, req OrderStatusUpdateRequest) (orders.Order, error) {
	var details []response.Detail
	status := strings.TrimSpace(req.Status)
	switch {
	case status == "":
		details = append(details, response.Detail{Field: "status", Issue: "is required"})
	case !orders.IsValidStatus(status):
		details = append(details, response.Detail{
			Field: "status",
			Issue: "must be one of pending_payment, placed, confirmed, preparing, out_for_delivery, delivered, cancelled",
		})
	}
	var note *string
	if req.Note != nil {
		trimmed := strings.TrimSpace(*req.Note)
		switch {
		case trimmed == "":
			note = nil
		case utf8.RuneCountInString(trimmed) > maxNoteLen:
			details = append(details, response.Detail{Field: "note", Issue: "must be at most 500 characters"})
		default:
			note = &trimmed
		}
	}
	if len(details) > 0 {
		return orders.Order{}, validationError(details...)
	}

	orderID, ok := parseUUIDParam(idStr)
	if !ok {
		return orders.Order{}, orderNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_status_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	locked, err := qtx.GetOrderForUpdate(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return orders.Order{}, orderNotFoundError()
		}
		return orders.Order{}, s.internalError(ctx, "admin_status_lock_order", err)
	}
	if locked.Status == string(orders.StatusPendingPayment) {
		return orders.Order{}, orderNotFoundError()
	}

	from := orders.OrderStatus(locked.Status)
	to := orders.OrderStatus(status)
	if !orders.CanTransition(from, to) {
		if to == orders.StatusCancelled && from != orders.StatusPlaced && from != orders.StatusConfirmed {
			return orders.Order{}, invalidStateError("order cannot be cancelled after preparation has started")
		}
		return orders.Order{}, invalidStateError("order status transition is not allowed")
	}

	var refundResult *refunds.IssueResult
	if to == orders.StatusCancelled && (from == orders.StatusPlaced || from == orders.StatusConfirmed) {
		result, refundErr := refunds.IssueInTx(ctx, tx, s.gw, s.now().UTC(), refunds.IssueParams{
			OrderID:         locked.ID,
			AmountPaise:     nil,
			Reason:          note,
			CreatedByUserID: &adminID,
		})
		if refundErr != nil {
			var providerErr *refunds.ProviderError
			if errors.As(refundErr, &providerErr) {
				if commitErr := tx.Commit(ctx); commitErr != nil {
					return orders.Order{}, s.internalError(ctx, "admin_status_refund_provider", errors.Join(providerErr.Err, commitErr))
				}
				if providerErr.Err != nil {
					return orders.Order{}, s.internalError(ctx, "admin_status_refund_provider", providerErr.Err)
				}
				return orders.Order{}, s.internalError(ctx, "admin_status_refund_provider", providerErr)
			}
			switch {
			case errors.Is(refundErr, refunds.ErrNoCapturedPayment):
				return orders.Order{}, invalidStateError("no captured payment to refund")
			case errors.Is(refundErr, refunds.ErrNothingToRefund):
				return orders.Order{}, invalidStateError("no remaining captured amount to refund")
			case errors.Is(refundErr, refunds.ErrAmountExceedsRemaining), errors.Is(refundErr, refunds.ErrInvalidAmount):
				return orders.Order{}, invalidStateError("refund amount exceeds remaining captured amount")
			default:
				return orders.Order{}, s.internalError(ctx, "admin_status_refund", refundErr)
			}
		}
		refundResult = &result
	}

	transition, err := orders.TransitionOrder(ctx, tx, locked.ID, to, &adminID, note)
	if err != nil {
		var invalid *orders.InvalidTransitionError
		if errors.As(err, &invalid) {
			return orders.Order{}, invalidStateError("order status transition is not allowed")
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return orders.Order{}, orderNotFoundError()
		}
		return orders.Order{}, s.internalError(ctx, "admin_status_transition", err)
	}

	current := transition.Order
	if to == orders.StatusCancelled {
		current, err = qtx.SetOrderCancellationReason(ctx, sqlc.SetOrderCancellationReasonParams{
			ID:                 locked.ID,
			CancellationReason: textValue(note),
		})
		if err != nil {
			return orders.Order{}, s.internalError(ctx, "admin_status_set_cancel_reason", err)
		}
	}

	if refundResult != nil {
		metadata := map[string]any{
			"source":             "admin_cancel",
			"refundId":           refundResult.Refund.ID.String(),
			"paymentId":          refundResult.Payment.ID.String(),
			"amountPaise":        refundResult.Refund.AmountPaise,
			"orderPaymentStatus": refundResult.OrderPaymentStatus,
		}
		if note != nil {
			metadata["reason"] = *note
		}
		if err := audit.Write(ctx, qtx, audit.Entry{
			ActorUserID: &adminID,
			Action:      audit.ActionOrderRefund,
			EntityType:  "order",
			EntityID:    locked.ID.String(),
			Metadata:    metadata,
		}); err != nil {
			return orders.Order{}, s.internalError(ctx, "admin_status_audit_refund", err)
		}
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionOrderStatusUpdate,
		EntityType:  "order",
		EntityID:    locked.ID.String(),
		Metadata: map[string]any{
			"from": string(from),
			"to":   string(to),
			"note": note,
		},
	}); err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_status_audit_status", err)
	}

	dto, err := orders.LoadOrder(ctx, qtx, current)
	if err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_status_load_order", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return orders.Order{}, s.internalError(ctx, "admin_status_commit", err)
	}
	if s.events != nil {
		s.events.EmitOrderEvent(ctx, transition.Event)
	}
	return dto, nil
}

// --- Audit trail (#92) ------------------------------------------------------

type normalizedAuditFilters struct {
	actor      *uuid.UUID
	action     pgtype.Text
	entityType pgtype.Text
	fromTs     pgtype.Timestamptz
	toTs       pgtype.Timestamptz
	page       int
	limit      int
}

const auditLogWhere = `
	($1::uuid IS NULL OR a.actor_user_id = $1::uuid)
	AND ($2::text IS NULL OR a.action = $2::text)
	AND ($3::text IS NULL OR a.entity_type = $3::text)
	AND ($4::timestamptz IS NULL OR a.created_at >= $4::timestamptz)
	AND ($5::timestamptz IS NULL OR a.created_at < $5::timestamptz)`

// ListAuditLogs returns one filtered page of the admin audit trail, newest
// first.
func (s *Service) ListAuditLogs(ctx context.Context, filters AuditLogFilters) ([]AuditLog, orders.PageMeta, error) {
	var details []response.Detail
	out := normalizedAuditFilters{page: filters.Page, limit: filters.Limit}

	actorRaw := strings.TrimSpace(filters.ActorUserID)
	if actorRaw != "" {
		parsed, err := uuid.Parse(actorRaw)
		if err != nil {
			details = append(details, response.Detail{Field: "actorUserId", Issue: "must be a valid UUID"})
		} else {
			out.actor = &parsed
		}
	}

	action := strings.TrimSpace(filters.Action)
	if action != "" {
		if utf8.RuneCountInString(action) > maxActionLen {
			details = append(details, response.Detail{Field: "action", Issue: "must be at most 120 characters"})
		} else {
			out.action = pgtype.Text{String: action, Valid: true}
		}
	}
	entityType := strings.TrimSpace(filters.EntityType)
	if entityType != "" {
		if utf8.RuneCountInString(entityType) > maxEntityTypeLen {
			details = append(details, response.Detail{Field: "entityType", Issue: "must be at most 60 characters"})
		} else {
			out.entityType = pgtype.Text{String: entityType, Valid: true}
		}
	}

	fromRaw := strings.TrimSpace(filters.FromDate)
	toRaw := strings.TrimSpace(filters.ToDate)
	var fromDate, toDate time.Time
	var fromOK, toOK bool
	if fromRaw != "" {
		parsed, ok := parseDateOnly(fromRaw)
		if !ok {
			details = append(details, response.Detail{Field: "from", Issue: "must be a date (YYYY-MM-DD)"})
		} else {
			fromDate, fromOK = parsed, true
			out.fromTs = timestamptzValue(startOfDayIST(parsed))
		}
	}
	if toRaw != "" {
		parsed, ok := parseDateOnly(toRaw)
		if !ok {
			details = append(details, response.Detail{Field: "to", Issue: "must be a date (YYYY-MM-DD)"})
		} else {
			toDate, toOK = parsed, true
			out.toTs = timestamptzValue(startOfDayIST(parsed).AddDate(0, 0, 1))
		}
	}
	if fromOK && toOK && fromDate.After(toDate) {
		details = append(details, response.Detail{Field: "from", Issue: "must not be after to"})
	}

	if filters.Page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if filters.Limit < 1 || filters.Limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return nil, orders.PageMeta{}, validationError(details...)
	}

	var actorArg any
	if out.actor != nil {
		actorArg = *out.actor
	}
	var total int64
	countSQL := `SELECT COUNT(*)::BIGINT FROM audit_logs a WHERE ` + auditLogWhere
	if err := s.pool.QueryRow(ctx, countSQL,
		actorArg, out.action, out.entityType, out.fromTs, out.toTs,
	).Scan(&total); err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "audit_logs_count", err)
	}

	offset := pageOffset(out.page, out.limit)
	listSQL := `SELECT a.id, a.actor_user_id, a.action, a.entity_type, a.entity_id,
		a.metadata, a.ip, a.created_at
		FROM audit_logs a
		WHERE ` + auditLogWhere + `
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT $6 OFFSET $7`
	rows, err := s.pool.Query(ctx, listSQL,
		actorArg, out.action, out.entityType, out.fromTs, out.toTs,
		int32(out.limit), offset,
	)
	if err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "audit_logs_list", err)
	}
	items := make([]AuditLog, 0, out.limit)
	for rows.Next() {
		var (
			id         uuid.UUID
			actor      uuid.NullUUID
			action     string
			entityType pgtype.Text
			entityID   pgtype.Text
			metadata   []byte
			ip         *netip.Addr
			createdAt  pgtype.Timestamptz
		)
		if err := rows.Scan(&id, &actor, &action, &entityType, &entityID, &metadata, &ip, &createdAt); err != nil {
			rows.Close()
			return nil, orders.PageMeta{}, s.internalError(ctx, "audit_logs_scan", err)
		}
		item := AuditLog{
			ID:        id.String(),
			Action:    action,
			Metadata:  jsonRawOrNull(metadata),
			CreatedAt: createdAt.Time.UTC().Format(time.RFC3339),
		}
		if actor.Valid {
			value := actor.UUID.String()
			item.ActorUserID = &value
		}
		if entityType.Valid {
			value := entityType.String
			item.EntityType = &value
		}
		if entityID.Valid {
			value := entityID.String
			item.EntityID = &value
		}
		if ip != nil {
			value := ip.String()
			item.IP = &value
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, orders.PageMeta{}, s.internalError(ctx, "audit_logs_rows", err)
	}
	rows.Close()

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(out.limit) - 1) / int64(out.limit))
	}
	return items, orders.PageMeta{
		Page:       out.page,
		Limit:      out.limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

// --- Admin customers (#82-#84) ----------------------------------------------

type normalizedUserFilters struct {
	q         pgtype.Text
	role      pgtype.Text
	isBlocked pgtype.Bool
	page      int
	limit     int
}

const userSelectColumns = `u.id, u.email::text, u.password_hash, u.full_name, u.phone,
	u.phone_verified_at, u.gender, u.avatar_key, u.role, u.email_verified_at,
	u.is_blocked, u.language, u.notifications_enabled, u.last_login_at,
	u.deleted_at, u.created_at, u.updated_at,
	(SELECT COUNT(*)::BIGINT FROM orders o
	 WHERE o.user_id = u.id AND o.status <> 'pending_payment') AS order_count,
	(SELECT COALESCE(SUM(o.total_paise), 0)::BIGINT FROM orders o
	 WHERE o.user_id = u.id AND o.status NOT IN ('pending_payment', 'cancelled'))
	- (SELECT COALESCE(SUM(r.amount_paise), 0)::BIGINT FROM refunds r
	   JOIN orders ro ON ro.id = r.order_id
	   WHERE ro.user_id = u.id AND ro.status NOT IN ('pending_payment', 'cancelled')
	     AND r.status = 'processed') AS lifetime_value`

const adminUserWhere = `
	u.deleted_at IS NULL
	AND ($1::text IS NULL OR
	     strpos(lower(u.full_name), lower($1::text)) > 0
	     OR strpos(lower(u.email::text), lower($1::text)) > 0
	     OR strpos(lower(COALESCE(u.phone, '')), lower($1::text)) > 0)
	AND ($2::text IS NULL OR u.role = $2::text)
	AND ($3::boolean IS NULL OR u.is_blocked = $3::boolean)`

func scanAdminUser(scanner interface{ Scan(...any) error }) (AdminUser, error) {
	var (
		u             sqlc.User
		orderCount    int64
		lifetimePaise int64
	)
	if err := scanner.Scan(
		&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone,
		&u.PhoneVerifiedAt, &u.Gender, &u.AvatarKey, &u.Role, &u.EmailVerifiedAt,
		&u.IsBlocked, &u.Language, &u.NotificationsEnabled, &u.LastLoginAt,
		&u.DeletedAt, &u.CreatedAt, &u.UpdatedAt, &orderCount, &lifetimePaise,
	); err != nil {
		return AdminUser{}, err
	}
	return AdminUser{
		UserDTO:            auth.UserDTOFromRow(u),
		IsBlocked:          u.IsBlocked,
		OrderCount:         int(orderCount),
		LifetimeValuePaise: lifetimePaise,
	}, nil
}

// ListUsers returns one page of non-deleted accounts with paid-order
// aggregates, newest first.
func (s *Service) ListUsers(ctx context.Context, filters AdminUserFilters) ([]AdminUser, orders.PageMeta, error) {
	var details []response.Detail
	out := normalizedUserFilters{page: filters.Page, limit: filters.Limit}

	q := strings.TrimSpace(filters.Q)
	if q != "" {
		switch {
		case utf8.RuneCountInString(q) < 2:
			details = append(details, response.Detail{Field: "q", Issue: "must be at least 2 characters"})
		case utf8.RuneCountInString(q) > maxSearchLen:
			details = append(details, response.Detail{Field: "q", Issue: "must be at most 120 characters"})
		default:
			out.q = pgtype.Text{String: q, Valid: true}
		}
	}
	role := strings.TrimSpace(filters.Role)
	if role != "" {
		switch role {
		case "customer", "admin":
			out.role = pgtype.Text{String: role, Valid: true}
		default:
			details = append(details, response.Detail{Field: "role", Issue: "must be one of customer, admin"})
		}
	}
	if filters.IsBlocked != nil {
		out.isBlocked = pgtype.Bool{Bool: *filters.IsBlocked, Valid: true}
	}
	if filters.Page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if filters.Limit < 1 || filters.Limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return nil, orders.PageMeta{}, validationError(details...)
	}

	var total int64
	countSQL := `SELECT COUNT(*)::BIGINT FROM users u WHERE ` + adminUserWhere
	if err := s.pool.QueryRow(ctx, countSQL, out.q, out.role, out.isBlocked).Scan(&total); err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "admin_users_count", err)
	}

	offset := pageOffset(out.page, out.limit)
	listSQL := `SELECT ` + userSelectColumns + `
		FROM users u
		WHERE ` + adminUserWhere + `
		ORDER BY u.created_at DESC, u.id DESC
		LIMIT $4 OFFSET $5`
	rows, err := s.pool.Query(ctx, listSQL, out.q, out.role, out.isBlocked, int32(out.limit), offset)
	if err != nil {
		return nil, orders.PageMeta{}, s.internalError(ctx, "admin_users_list", err)
	}
	items := make([]AdminUser, 0, out.limit)
	for rows.Next() {
		item, err := scanAdminUser(rows)
		if err != nil {
			rows.Close()
			return nil, orders.PageMeta{}, s.internalError(ctx, "admin_users_scan", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, orders.PageMeta{}, s.internalError(ctx, "admin_users_rows", err)
	}
	rows.Close()

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(out.limit) - 1) / int64(out.limit))
	}
	return items, orders.PageMeta{
		Page:       out.page,
		Limit:      out.limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

func loadAdminUser(ctx context.Context, db dbQuerier, userID uuid.UUID) (AdminUser, error) {
	row := db.QueryRow(ctx,
		`SELECT `+userSelectColumns+` FROM users u WHERE u.id = $1 AND u.deleted_at IS NULL`, userID)
	return scanAdminUser(row)
}

// GetUser returns one non-deleted account with address count and latest five
// paid order summaries.
func (s *Service) GetUser(ctx context.Context, idStr string) (AdminUserDetail, error) {
	id, ok := parseUUIDParam(idStr)
	if !ok {
		return AdminUserDetail{}, userNotFoundError()
	}
	user, err := loadAdminUser(ctx, s.pool, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminUserDetail{}, userNotFoundError()
		}
		return AdminUserDetail{}, s.internalError(ctx, "admin_user_lookup", err)
	}

	var addressesCount int64
	if err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*)::BIGINT FROM addresses WHERE user_id = $1 AND deleted_at IS NULL`, id,
	).Scan(&addressesCount); err != nil {
		return AdminUserDetail{}, s.internalError(ctx, "admin_user_addresses_count", err)
	}

	orderRows, err := s.pool.Query(ctx, `
		SELECT id FROM orders
		WHERE user_id = $1 AND status <> 'pending_payment'
		ORDER BY placed_at DESC NULLS LAST, created_at DESC, id DESC
		LIMIT 5`, id)
	if err != nil {
		return AdminUserDetail{}, s.internalError(ctx, "admin_user_recent_orders", err)
	}
	orderIDs := make([]uuid.UUID, 0, 5)
	for orderRows.Next() {
		var orderID uuid.UUID
		if err := orderRows.Scan(&orderID); err != nil {
			orderRows.Close()
			return AdminUserDetail{}, s.internalError(ctx, "admin_user_recent_orders_scan", err)
		}
		orderIDs = append(orderIDs, orderID)
	}
	if err := orderRows.Err(); err != nil {
		orderRows.Close()
		return AdminUserDetail{}, s.internalError(ctx, "admin_user_recent_orders_rows", err)
	}
	orderRows.Close()

	recent := make([]orders.OrderSummary, 0, len(orderIDs))
	for _, orderID := range orderIDs {
		row, err := s.q.GetOrderByID(ctx, orderID)
		if err != nil {
			return AdminUserDetail{}, s.internalError(ctx, "admin_user_recent_order_load", err)
		}
		orderItems, err := s.q.ListOrderItemsByOrder(ctx, orderID)
		if err != nil {
			return AdminUserDetail{}, s.internalError(ctx, "admin_user_recent_items", err)
		}
		recent = append(recent, orders.OrderSummaryFromRow(row, orderItems))
	}

	return AdminUserDetail{
		AdminUser:      user,
		AddressesCount: int(addressesCount),
		RecentOrders:   recent,
	}, nil
}

// UpdateUser changes an account's role and/or blocked state with self and
// last-active-admin guards, refresh-token revocation and an audit row.
func (s *Service) UpdateUser(ctx context.Context, adminID uuid.UUID, idStr string, req AdminUserUpdateRequest) (AdminUser, error) {
	if !req.Role.Set && !req.IsBlocked.Set {
		return AdminUser{}, validationError(response.Detail{Field: "body", Issue: "at least one field is required"})
	}
	var details []response.Detail
	var requestedRole string
	if req.Role.Set {
		trimmed := strings.TrimSpace(req.Role.Value)
		switch {
		case req.Role.Null || (trimmed != "customer" && trimmed != "admin"):
			details = append(details, response.Detail{Field: "role", Issue: "must be one of customer, admin"})
		default:
			requestedRole = trimmed
		}
	}
	var requestedBlocked bool
	if req.IsBlocked.Set {
		if req.IsBlocked.Null {
			details = append(details, response.Detail{Field: "isBlocked", Issue: "must be a boolean"})
		} else {
			requestedBlocked = req.IsBlocked.Value
		}
	}
	if len(details) > 0 {
		return AdminUser{}, validationError(details...)
	}

	userID, ok := parseUUIDParam(idStr)
	if !ok {
		return AdminUser{}, userNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminUser{}, s.internalError(ctx, "admin_user_update_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if _, err := qtx.LockUserByID(ctx, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminUser{}, userNotFoundError()
		}
		return AdminUser{}, s.internalError(ctx, "admin_user_update_lock", err)
	}
	current, err := qtx.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminUser{}, userNotFoundError()
		}
		return AdminUser{}, s.internalError(ctx, "admin_user_update_load", err)
	}

	newRole := current.Role
	if req.Role.Set {
		newRole = requestedRole
	}
	newBlocked := current.IsBlocked
	if req.IsBlocked.Set {
		newBlocked = requestedBlocked
	}

	if userID == adminID {
		if req.IsBlocked.Set && newBlocked {
			return AdminUser{}, invalidStateError("admins cannot block their own account")
		}
		if req.Role.Set && newRole != "admin" {
			return AdminUser{}, invalidStateError("admins cannot demote their own account")
		}
	}
	if current.Role == "admin" && !current.IsBlocked && (newRole != "admin" || newBlocked) {
		var otherActiveAdmins int64
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*)::BIGINT FROM users
			WHERE role = 'admin' AND NOT is_blocked AND deleted_at IS NULL AND id <> $1`, userID,
		).Scan(&otherActiveAdmins); err != nil {
			return AdminUser{}, s.internalError(ctx, "admin_user_update_admin_count", err)
		}
		if otherActiveAdmins == 0 {
			return AdminUser{}, invalidStateError("cannot remove or block the last active admin")
		}
	}

	if req.Role.Set && newRole != current.Role {
		if _, err := qtx.SetUserRole(ctx, sqlc.SetUserRoleParams{ID: userID, Role: newRole}); err != nil {
			return AdminUser{}, s.internalError(ctx, "admin_user_update_role", err)
		}
	}
	if req.IsBlocked.Set && newBlocked != current.IsBlocked {
		if _, err := qtx.SetUserBlocked(ctx, sqlc.SetUserBlockedParams{ID: userID, IsBlocked: newBlocked}); err != nil {
			return AdminUser{}, s.internalError(ctx, "admin_user_update_blocked", err)
		}
	}

	shouldRevoke := (req.IsBlocked.Set && newBlocked) || (current.Role == "admin" && newRole == "customer")
	if shouldRevoke {
		if err := qtx.RevokeAllUserRefreshTokens(ctx, userID); err != nil {
			return AdminUser{}, s.internalError(ctx, "admin_user_update_revoke", err)
		}
	}

	metadata := make(map[string]any, 2)
	if req.Role.Set {
		metadata["role"] = map[string]any{"from": current.Role, "to": newRole}
	}
	if req.IsBlocked.Set {
		metadata["isBlocked"] = map[string]any{"from": current.IsBlocked, "to": newBlocked}
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionUserUpdate,
		EntityType:  "user",
		EntityID:    userID.String(),
		Metadata:    metadata,
	}); err != nil {
		return AdminUser{}, s.internalError(ctx, "admin_user_update_audit", err)
	}

	updated, err := loadAdminUser(ctx, tx, userID)
	if err != nil {
		return AdminUser{}, s.internalError(ctx, "admin_user_update_reload", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminUser{}, s.internalError(ctx, "admin_user_update_commit", err)
	}
	return updated, nil
}

// --- Shared helpers ---------------------------------------------------------

func parseDateOnly(raw string) (time.Time, bool) {
	if len(raw) != len(dateLayout) {
		return time.Time{}, false
	}
	parsed, err := time.ParseInLocation(dateLayout, raw, kolkataLocation)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func startOfDayIST(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, kolkataLocation).UTC()
}

func timestamptzValue(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func pageOffset(page, limit int) int32 {
	if limit <= 0 {
		return 0
	}
	if int64(page-1) > maxPostgresOffset/int64(limit) {
		return int32(maxPostgresOffset)
	}
	return int32((page - 1) * limit)
}

func parseUUIDParam(raw string) (uuid.UUID, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return uuid.Nil, false
	}
	parsed, err := uuid.Parse(trimmed)
	if err != nil {
		return uuid.Nil, false
	}
	return parsed, true
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	value := v.String
	return &value
}

func textValue(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func jsonRawOrNull(raw []byte) []byte {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return []byte("null")
	}
	copied := make([]byte, len(raw))
	copy(copied, raw)
	return copied
}

func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	if err != nil {
		logger.ErrorContext(ctx, "admin operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "admin operation failed", "scope", scope)
	}
	return internalServerError()
}
