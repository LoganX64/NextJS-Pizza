package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/testutil"
)

func m2Setup(t *testing.T) (*config.Config, *pgxpool.Pool) {
	t.Helper()
	cfg := testutil.TestConfig(t)
	pool := testutil.NewPool(t, cfg)
	testutil.ResetAndMigrate(t, cfg, pool)
	return cfg, pool
}

func newUUID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid.NewV7: %v", err)
	}
	return id
}

func newOrderNumber(t *testing.T) string {
	t.Helper()
	return "PZTEST-" + newUUID(t).String()
}

func mustExec(t *testing.T, pool *pgxpool.Pool, query string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), query, args...); err != nil {
		t.Fatalf("exec failed: %v\nSQL: %s", err, query)
	}
}

func expectPgError(t *testing.T, pool *pgxpool.Pool, query string, args []any, code string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), query, args...)
	if err == nil {
		t.Fatalf("expected SQLSTATE %s but statement succeeded\nSQL: %s", code, query)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("expected SQLSTATE %s, got %v\nSQL: %s", code, err, query)
	}
}

func queryInt(t *testing.T, pool *pgxpool.Pool, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("query int failed: %v\nSQL: %s", err, query)
	}
	return n
}

func queryString(t *testing.T, pool *pgxpool.Pool, query string, args ...any) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&s); err != nil {
		t.Fatalf("query string failed: %v\nSQL: %s", err, query)
	}
	return s
}

func tableCount(t *testing.T, pool *pgxpool.Pool, table string) int64 {
	t.Helper()
	return queryInt(t, pool, "SELECT count(*) FROM "+table)
}

func insertTestUser(t *testing.T, pool *pgxpool.Pool, email, role string) uuid.UUID {
	t.Helper()
	id := newUUID(t)
	mustExec(t, pool, `INSERT INTO users (id, email, password_hash, full_name, role) VALUES ($1, $2, 'hash', 'Test User', $3)`, id, email, role)
	return id
}

func pgBool(v bool) pgtype.Bool   { return pgtype.Bool{Bool: v, Valid: true} }
func pgText(v string) pgtype.Text { return pgtype.Text{String: v, Valid: true} }
func pgInt4(v int32) pgtype.Int4  { return pgtype.Int4{Int32: v, Valid: true} }
func boolPointer(v bool) *bool    { return &v }

func nullableUUID(id uuid.UUID) uuid.NullUUID {
	if id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: id, Valid: true}
}

func matchBoolPtr(v pgtype.Bool, want *bool) bool {
	if want == nil {
		return !v.Valid
	}
	return v.Valid && v.Bool == *want
}

func matchTextPtr(v pgtype.Text, want *string) bool {
	if want == nil {
		return !v.Valid
	}
	return v.Valid && v.String == *want
}

func matchInt32Ptr(v pgtype.Int4, want *int32) bool {
	if want == nil {
		return !v.Valid
	}
	return v.Valid && v.Int32 == *want
}

// --- Product helpers -------------------------------------------------------

const insertProductSQL = `INSERT INTO products (
    id, slug, name, description, image_url, category_type, base_price_paise,
    is_veg, shape, is_popular, popular_rank, popular_tag,
    is_recommended, recommendation_rank, deleted_at
) VALUES (
    $1, $2, $3, 'desc', '/img.png', $4, $5,
    $6, $7, $8, $9, $10,
    $11, $12, $13
)`

type testProduct struct {
	ID                 uuid.UUID
	Slug               string
	CategoryType       string
	Price              int64
	IsVeg              pgtype.Bool
	Shape              pgtype.Text
	IsPopular          bool
	PopularRank        pgtype.Int4
	PopularTag         pgtype.Text
	IsRecommended      bool
	RecommendationRank pgtype.Int4
	DeletedAt          pgtype.Timestamptz
}

func validPizza(t *testing.T, slug string) testProduct {
	t.Helper()
	return testProduct{
		ID:           newUUID(t),
		Slug:         slug,
		CategoryType: "pizza",
		Price:        10000,
		IsVeg:        pgBool(true),
		Shape:        pgText("round"),
	}
}

func validBeverage(t *testing.T, slug string) testProduct {
	t.Helper()
	return testProduct{
		ID:           newUUID(t),
		Slug:         slug,
		CategoryType: "beverage",
		Price:        6000,
	}
}

func (p testProduct) insertArgs() []any {
	return []any{
		p.ID, p.Slug, p.Slug + " name", p.CategoryType, p.Price,
		p.IsVeg, p.Shape, p.IsPopular, p.PopularRank, p.PopularTag,
		p.IsRecommended, p.RecommendationRank, p.DeletedAt,
	}
}

func insertTestProduct(t *testing.T, pool *pgxpool.Pool, p testProduct) {
	t.Helper()
	mustExec(t, pool, insertProductSQL, p.insertArgs()...)
}

func expectProductError(t *testing.T, pool *pgxpool.Pool, p testProduct, code string) {
	t.Helper()
	expectPgError(t, pool, insertProductSQL, p.insertArgs(), code)
}

func insertTestTopping(t *testing.T, pool *pgxpool.Pool, slug string) uuid.UUID {
	t.Helper()
	id := newUUID(t)
	mustExec(t, pool, `INSERT INTO toppings (id, slug, name, price_paise, is_veg) VALUES ($1, $2, $3, 5000, true)`, id, slug, slug)
	return id
}

// --- Order helpers ---------------------------------------------------------

const insertOrderSQL = `INSERT INTO orders (
    id, order_number, user_id, status, payment_status, payment_method,
    address_snapshot, subtotal_paise, delivery_fee_paise, total_paise, idempotency_key
) VALUES ($1, $2, $3, $4, $5, $6, '{}'::jsonb, $7, $8, $9, $10)`

func orderArgs(id uuid.UUID, number string, userID uuid.UUID, status, paymentStatus, method string, subtotal, delivery, total int64, idem pgtype.Text) []any {
	return []any{id, number, userID, status, paymentStatus, method, subtotal, delivery, total, idem}
}

func insertTestOrder(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, idem pgtype.Text) uuid.UUID {
	t.Helper()
	id := newUUID(t)
	mustExec(t, pool, insertOrderSQL, orderArgs(id, newOrderNumber(t), userID, "placed", "paid", "online", 100, 10, 110, idem)...)
	return id
}

const insertOrderItemSQL = `INSERT INTO order_items (
    id, order_id, product_id, product_slug, name_snapshot, image_snapshot,
    category_snapshot, is_veg_snapshot, base_price_paise, unit_price_paise,
    quantity, line_total_paise, toppings_snapshot
) VALUES ($1, $2, $3, $4, $5, '/img.png', $6, $7, $8, $9, $10, $11, $12)`

func orderItemArgs(id, orderID, productID uuid.UUID, productSlug, name, category string, isVeg pgtype.Bool, base, unit int64, qty int32, lineTotal int64, toppings []byte) []any {
	return []any{
		id, orderID, nullableUUID(productID), productSlug, name, category, isVeg,
		base, unit, qty, lineTotal, toppings,
	}
}

const insertPaymentSQL = `INSERT INTO payments (
    id, order_id, provider, provider_order_id, provider_payment_id,
    provider_signature, amount_paise, status, method, raw_response
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`

func paymentArgs(id, orderID uuid.UUID, provider string, providerOrderID, providerPaymentID, providerSignature pgtype.Text, amount int64, status string, method pgtype.Text, raw []byte) []any {
	return []any{
		id, orderID, provider, providerOrderID, providerPaymentID,
		providerSignature, amount, status, method, raw,
	}
}
