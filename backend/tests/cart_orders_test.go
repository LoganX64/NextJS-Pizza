package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestM2CartOrderPaymentSchemaConstraints(t *testing.T) {
	_, pool := m2Setup(t)
	ctx := context.Background()

	userID := insertTestUser(t, pool, "orders@example.com", "customer")
	otherUserID := insertTestUser(t, pool, "other@example.com", "customer")
	cartProduct := validPizza(t, "cart-product")
	insertTestProduct(t, pool, cartProduct)
	toppingID := insertTestTopping(t, pool, "cheese")

	// --- Carts -------------------------------------------------------------
	cartID := newUUID(t)
	mustExec(t, pool, `INSERT INTO carts (id, user_id) VALUES ($1, $2)`, cartID, userID)
	expectPgError(t, pool, `INSERT INTO carts (id, user_id) VALUES ($1, $2)`, []any{newUUID(t), userID}, "23505")
	expectPgError(t, pool, `INSERT INTO carts (id) VALUES ($1)`, []any{newUUID(t)}, "23502")
	expectPgError(t, pool, `INSERT INTO carts (id, user_id) VALUES ($1, $2)`, []any{newUUID(t), newUUID(t)}, "23503")

	const cartItemSQL = `INSERT INTO cart_items (
		id, cart_id, product_id, quantity, topping_ids, unit_price_paise, customization_key
	) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	cartItemID := newUUID(t)
	mustExec(t, pool, cartItemSQL, cartItemID, cartID, cartProduct.ID, int32(20), []byte(`[]`), int64(10000), "k1")

	expectPgError(t, pool, cartItemSQL, []any{newUUID(t), cartID, cartProduct.ID, int32(0), []byte(`[]`), int64(10000), "q-zero"}, "23514")
	expectPgError(t, pool, cartItemSQL, []any{newUUID(t), cartID, cartProduct.ID, int32(21), []byte(`[]`), int64(10000), "q-max"}, "23514")
	expectPgError(t, pool, cartItemSQL, []any{newUUID(t), cartID, cartProduct.ID, int32(1), []byte(`{}`), int64(10000), "bad-toppings"}, "23514")
	expectPgError(t, pool, cartItemSQL, []any{newUUID(t), cartID, cartProduct.ID, int32(1), []byte(`[]`), int64(-1), "neg-price"}, "23514")
	expectPgError(t, pool, cartItemSQL, []any{newUUID(t), cartID, cartProduct.ID, int32(1), []byte(`[]`), int64(10000), "k1"}, "23505")
	expectPgError(t, pool, cartItemSQL, []any{newUUID(t), cartID, newUUID(t), int32(1), []byte(`[]`), int64(10000), "missing-product"}, "23503")

	// A product referenced by an active cart line cannot be hard-deleted.
	expectPgError(t, pool, `DELETE FROM products WHERE id = $1`, []any{cartProduct.ID}, "23503")

	mustExec(t, pool, `INSERT INTO cart_item_toppings (cart_item_id, topping_id) VALUES ($1, $2)`, cartItemID, toppingID)
	expectPgError(t, pool, `INSERT INTO cart_item_toppings (cart_item_id, topping_id) VALUES ($1, $2)`, []any{cartItemID, toppingID}, "23505")
	expectPgError(t, pool, `INSERT INTO cart_item_toppings (cart_item_id, topping_id) VALUES ($1, $2)`, []any{cartItemID, newUUID(t)}, "23503")

	// Deleting the cart cascades items and their topping links.
	mustExec(t, pool, `DELETE FROM carts WHERE id = $1`, cartID)
	if got := queryInt(t, pool, `SELECT count(*) FROM cart_items WHERE cart_id = $1`, cartID); got != 0 {
		t.Errorf("cart_items after cart delete = %d, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM cart_item_toppings WHERE cart_item_id = $1`, cartItemID); got != 0 {
		t.Errorf("cart_item_toppings after cart delete = %d, want 0", got)
	}

	// --- Orders: login-only, no guest columns ------------------------------
	guestSQL := `INSERT INTO orders (id, order_number, status, address_snapshot, subtotal_paise, delivery_fee_paise, total_paise)
		VALUES ($1, $2, 'placed', '{}'::jsonb, 0, 0, 0)`
	expectPgError(t, pool, guestSQL, []any{newUUID(t), "GUEST-1"}, "23502")
	if got := queryInt(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name IN ('orders', 'carts') AND (column_name LIKE 'guest%' OR column_name IN ('session_id', 'anonymous_id'))`); got != 0 {
		t.Errorf("guest columns present on orders/carts: %d", got)
	}
	for _, table := range []string{"orders", "carts"} {
		if got := queryInt(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND table_name = $1 AND column_name = 'user_id' AND is_nullable = 'NO'`, table); got != 1 {
			t.Errorf("%s.user_id is not NOT NULL", table)
		}
	}

	orderOne := insertTestOrder(t, pool, userID, pgText("idem-1"))
	orderOneNumber := queryString(t, pool, `SELECT order_number FROM orders WHERE id = $1`, orderOne)

	// Unique order number.
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), orderOneNumber, userID, "placed", "paid", "online", 100, 10, 110, pgText("idem-other")), "23505")
	// Idempotency key is unique per user, not globally.
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), newOrderNumber(t), userID, "placed", "paid", "online", 100, 10, 110, pgText("idem-1")), "23505")
	insertTestOrder(t, pool, otherUserID, pgText("idem-1"))
	// Multiple NULL idempotency keys are allowed for the same user.
	insertTestOrder(t, pool, userID, pgtype.Text{})
	insertTestOrder(t, pool, userID, pgtype.Text{})

	// Enum and check constraints.
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), newOrderNumber(t), userID, "shipped", "paid", "online", 100, 10, 110, pgtype.Text{}), "23514")
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), newOrderNumber(t), userID, "placed", "captured", "online", 100, 10, 110, pgtype.Text{}), "23514")
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), newOrderNumber(t), userID, "placed", "paid", "cod", 100, 10, 110, pgtype.Text{}), "23514")
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), newOrderNumber(t), userID, "placed", "paid", "online", -1, 0, 0, pgtype.Text{}), "23514")
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), newOrderNumber(t), userID, "placed", "paid", "online", 0, 0, -1, pgtype.Text{}), "23514")
	expectPgError(t, pool, `INSERT INTO orders (id, order_number, user_id, status, address_snapshot, subtotal_paise, delivery_fee_paise, total_paise)
		VALUES ($1, $2, $3, 'placed', '[]'::jsonb, 0, 0, 0)`, []any{newUUID(t), newOrderNumber(t), userID}, "23514")
	expectPgError(t, pool, `INSERT INTO orders (id, order_number, user_id, status, address_snapshot, subtotal_paise, delivery_fee_paise, total_paise, special_instructions)
		VALUES ($1, $2, $3, 'placed', '{}'::jsonb, 0, 0, 0, $4)`, []any{newUUID(t), newOrderNumber(t), userID, strings.Repeat("a", 501)}, "23514")
	expectPgError(t, pool, insertOrderSQL, orderArgs(newUUID(t), newOrderNumber(t), newUUID(t), "placed", "paid", "online", 0, 0, 0, pgtype.Text{}), "23503")

	// --- Order items and snapshots ----------------------------------------
	orderItemID := newUUID(t)
	mustExec(t, pool, insertOrderItemSQL,
		orderItemArgs(orderItemID, orderOne, cartProduct.ID, "margherita", "Margherita Pizza", "pizza", pgBool(true), 100, 100, 1, 100, []byte(`[]`))...)

	expectPgError(t, pool, insertOrderItemSQL, orderItemArgs(newUUID(t), orderOne, cartProduct.ID, "margherita", "Margherita Pizza", "pizza", pgBool(true), 100, 100, 0, 100, []byte(`[]`)), "23514")
	expectPgError(t, pool, insertOrderItemSQL, orderItemArgs(newUUID(t), orderOne, cartProduct.ID, "margherita", "Margherita Pizza", "drink", pgBool(true), 100, 100, 1, 100, []byte(`[]`)), "23514")
	expectPgError(t, pool, insertOrderItemSQL, orderItemArgs(newUUID(t), orderOne, cartProduct.ID, "margherita", "Margherita Pizza", "pizza", pgBool(true), 100, 100, 1, 100, []byte(`{}`)), "23514")
	expectPgError(t, pool, insertOrderItemSQL, orderItemArgs(newUUID(t), orderOne, cartProduct.ID, "margherita", "Margherita Pizza", "pizza", pgBool(true), 100, 100, 1, -1, []byte(`[]`)), "23514")
	expectPgError(t, pool, insertOrderItemSQL, orderItemArgs(newUUID(t), newUUID(t), cartProduct.ID, "margherita", "Margherita Pizza", "pizza", pgBool(true), 100, 100, 1, 100, []byte(`[]`)), "23503")

	// Hard-deleting the product keeps the order line with null product_id and intact snapshots.
	mustExec(t, pool, `DELETE FROM products WHERE id = $1`, cartProduct.ID)
	var productIsNull bool
	var snapSlug, snapName string
	var snapBase int64
	var snapToppings []byte
	if err := pool.QueryRow(ctx, `SELECT product_id IS NULL, product_slug, name_snapshot, base_price_paise, toppings_snapshot
		FROM order_items WHERE id = $1`, orderItemID).Scan(&productIsNull, &snapSlug, &snapName, &snapBase, &snapToppings); err != nil {
		t.Fatalf("read order item after product delete: %v", err)
	}
	if !productIsNull || snapSlug != "margherita" || snapName != "Margherita Pizza" || snapBase != 100 || string(snapToppings) != "[]" {
		t.Errorf("order item snapshot after product delete: null=%t slug=%q name=%q base=%d toppings=%s", productIsNull, snapSlug, snapName, snapBase, snapToppings)
	}

	// --- Order status history ---------------------------------------------
	const historySQL = `INSERT INTO order_status_history (id, order_id, from_status, to_status) VALUES ($1, $2, $3, $4)`
	mustExec(t, pool, historySQL, newUUID(t), orderOne, pgtype.Text{}, "placed")
	mustExec(t, pool, historySQL, newUUID(t), orderOne, pgText("placed"), "confirmed")
	expectPgError(t, pool, historySQL, []any{newUUID(t), orderOne, pgtype.Text{}, "shipped"}, "23514")
	expectPgError(t, pool, historySQL, []any{newUUID(t), orderOne, pgText("shipped"), "confirmed"}, "23514")
	expectPgError(t, pool, historySQL, []any{newUUID(t), newUUID(t), pgtype.Text{}, "placed"}, "23503")

	// --- Payments ----------------------------------------------------------
	paymentID := newUUID(t)
	mustExec(t, pool, insertPaymentSQL, paymentArgs(paymentID, orderOne, "mock", pgText("order-1"), pgText("pay-1"), pgText("sig"), 110, "captured", pgText("online"), []byte(`{}`))...)
	// (provider, provider_payment_id) is unique when non-null.
	expectPgError(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), orderOne, "mock", pgText("order-2"), pgText("pay-1"), pgText("sig"), 110, "captured", pgText("online"), []byte(`{}`)), "23505")
	// NULL provider_payment_id rows are not restricted by the partial unique index.
	mustExec(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), orderOne, "mock", pgText("order-null-1"), pgtype.Text{}, pgtype.Text{}, 110, "created", pgtype.Text{}, []byte(`{}`))...)
	mustExec(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), orderOne, "mock", pgText("order-null-2"), pgtype.Text{}, pgtype.Text{}, 110, "created", pgtype.Text{}, []byte(`{}`))...)

	expectPgError(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), orderOne, "razorpay", pgText("order-x"), pgText("pay-x"), pgText("sig"), 110, "captured", pgText("online"), []byte(`{}`)), "23514")
	expectPgError(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), orderOne, "mock", pgText("order-x"), pgText("pay-x"), pgText("sig"), -1, "captured", pgText("online"), []byte(`{}`)), "23514")
	expectPgError(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), orderOne, "mock", pgText("order-x"), pgText("pay-x"), pgText("sig"), 110, "paid", pgText("online"), []byte(`{}`)), "23514")
	expectPgError(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), newUUID(t), "mock", pgText("order-x"), pgText("pay-x"), pgText("sig"), 110, "captured", pgText("online"), []byte(`{}`)), "23503")

	// --- Refunds -----------------------------------------------------------
	const refundSQL = `INSERT INTO refunds (id, payment_id, order_id, amount_paise, status) VALUES ($1, $2, $3, $4, $5)`
	mustExec(t, pool, refundSQL, newUUID(t), paymentID, orderOne, int64(110), "processed")
	expectPgError(t, pool, refundSQL, []any{newUUID(t), paymentID, orderOne, int64(0), "processed"}, "23514")
	expectPgError(t, pool, refundSQL, []any{newUUID(t), paymentID, orderOne, int64(-1), "processed"}, "23514")
	expectPgError(t, pool, refundSQL, []any{newUUID(t), paymentID, orderOne, int64(1), "done"}, "23514")
	expectPgError(t, pool, refundSQL, []any{newUUID(t), newUUID(t), orderOne, int64(1), "pending"}, "23503")
	expectPgError(t, pool, refundSQL, []any{newUUID(t), paymentID, newUUID(t), int64(1), "pending"}, "23503")

	// --- Order number counters --------------------------------------------
	mustExec(t, pool, `INSERT INTO order_number_counters (day, last_value) VALUES ('2026-12-01', 1)`)
	expectPgError(t, pool, `INSERT INTO order_number_counters (day, last_value) VALUES ('2026-12-01', 2)`, nil, "23505")
	expectPgError(t, pool, `INSERT INTO order_number_counters (day, last_value) VALUES ('2026-12-02', -1)`, nil, "23514")

	// --- Deleting an order cascades items, history and payments -----------
	cascadeOrder := insertTestOrder(t, pool, userID, pgtype.Text{})
	cascadeProduct := validPizza(t, "cascade-product")
	insertTestProduct(t, pool, cascadeProduct)
	mustExec(t, pool, insertOrderItemSQL,
		orderItemArgs(newUUID(t), cascadeOrder, cascadeProduct.ID, "cascade-product", "Cascade Pizza", "pizza", pgBool(true), 100, 100, 1, 100, []byte(`[]`))...)
	mustExec(t, pool, historySQL, newUUID(t), cascadeOrder, pgtype.Text{}, "placed")
	mustExec(t, pool, insertPaymentSQL, paymentArgs(newUUID(t), cascadeOrder, "mock", pgText("order-cascade"), pgText("pay-cascade"), pgText("sig"), 110, "captured", pgText("online"), []byte(`{}`))...)

	mustExec(t, pool, `DELETE FROM orders WHERE id = $1`, cascadeOrder)
	if got := queryInt(t, pool, `SELECT count(*) FROM order_items WHERE order_id = $1`, cascadeOrder); got != 0 {
		t.Errorf("order_items after order delete = %d, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM order_status_history WHERE order_id = $1`, cascadeOrder); got != 0 {
		t.Errorf("order_status_history after order delete = %d, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM payments WHERE order_id = $1`, cascadeOrder); got != 0 {
		t.Errorf("payments after order delete = %d, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM products WHERE id = $1`, cascadeProduct.ID); got != 1 {
		t.Errorf("cascade product should remain after order delete")
	}
}
