package tests

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestM2AddressRestaurantSchemaConstraints(t *testing.T) {
	_, pool := m2Setup(t)
	ctx := context.Background()

	// --- Addresses ---------------------------------------------------------
	userID := insertTestUser(t, pool, "address@example.com", "customer")
	const insertAddressSQL = `INSERT INTO addresses (
		id, user_id, recipient_name, phone, line1, city, state, postal_code, is_default, deleted_at
	) VALUES ($1, $2, 'Recipient', '+919800098998', '12 Street', 'New Delhi', 'New Delhi', $3, $4, $5)`

	mustExec(t, pool, insertAddressSQL, newUUID(t), userID, "110001", false, pgtype.Timestamptz{})
	// Six-digit PIN guard.
	expectPgError(t, pool, insertAddressSQL, []any{newUUID(t), userID, "11000", false, pgtype.Timestamptz{}}, "23514")
	expectPgError(t, pool, insertAddressSQL, []any{newUUID(t), userID, "11000a", false, pgtype.Timestamptz{}}, "23514")

	// One active default per user (partial unique index).
	firstDefault := newUUID(t)
	mustExec(t, pool, insertAddressSQL, firstDefault, userID, "110001", true, pgtype.Timestamptz{})
	expectPgError(t, pool, insertAddressSQL, []any{newUUID(t), userID, "110001", true, pgtype.Timestamptz{}}, "23505")

	// Soft-deleting the default frees the slot.
	mustExec(t, pool, `UPDATE addresses SET deleted_at = now() WHERE id = $1`, firstDefault)
	secondDefault := newUUID(t)
	mustExec(t, pool, insertAddressSQL, secondDefault, userID, "110001", true, pgtype.Timestamptz{})
	mustExec(t, pool, `UPDATE addresses SET deleted_at = now() WHERE id = $1`, secondDefault)
	mustExec(t, pool, insertAddressSQL, newUUID(t), userID, "110001", true, pgtype.Timestamptz{})

	// Add a non-default address; multiple non-default rows are allowed.
	mustExec(t, pool, insertAddressSQL, newUUID(t), userID, "110001", false, pgtype.Timestamptz{})
	if got := queryInt(t, pool, `SELECT count(*) FROM addresses WHERE user_id = $1 AND deleted_at IS NULL`, userID); got != 3 {
		t.Errorf("active addresses = %d, want 3", got)
	}

	// Addresses require an existing user and cascade from the user.
	expectPgError(t, pool, insertAddressSQL, []any{newUUID(t), newUUID(t), "110001", false, pgtype.Timestamptz{}}, "23503")
	mustExec(t, pool, `DELETE FROM users WHERE id = $1`, userID)
	if got := queryInt(t, pool, `SELECT count(*) FROM addresses WHERE user_id = $1`, userID); got != 0 {
		t.Errorf("addresses after user delete = %d, want 0", got)
	}

	// --- Restaurants -------------------------------------------------------
	restaurantID := newUUID(t)
	mustExec(t, pool, `INSERT INTO restaurants (id, name, phone, email, address_line1, city, state, postal_code)
		VALUES ($1, 'Pizzaiolo', '+91 9800 098 998', 'hello@pizzaiolo.com', '12 Street', 'New Delhi', 'New Delhi', '110001')`, restaurantID)

	var slug, country, currency, timezone string
	var deliveryFee, freeThreshold, minOrder, catalogVersion int64
	var eta int32
	var accepting, taxInclusive bool
	if err := pool.QueryRow(ctx, `SELECT slug, country, currency, timezone, delivery_fee_paise, free_delivery_threshold_paise,
		min_order_paise, estimated_delivery_minutes, is_accepting_orders, tax_inclusive, catalog_version
		FROM restaurants WHERE id = $1`, restaurantID).Scan(
		&slug, &country, &currency, &timezone, &deliveryFee, &freeThreshold,
		&minOrder, &eta, &accepting, &taxInclusive, &catalogVersion); err != nil {
		t.Fatalf("read restaurant defaults: %v", err)
	}
	if slug != "pizzaiolo-new-delhi" || country != "IN" || currency != "INR" || timezone != "Asia/Kolkata" ||
		deliveryFee != 4900 || freeThreshold != 49900 || minOrder != 0 || eta != 45 ||
		!accepting || !taxInclusive || catalogVersion != 1 {
		t.Errorf("unexpected restaurant defaults: slug=%q country=%q currency=%q timezone=%q delivery=%d threshold=%d min=%d eta=%d accepting=%t taxInclusive=%t catalogVersion=%d",
			slug, country, currency, timezone, deliveryFee, freeThreshold, minOrder, eta, accepting, taxInclusive, catalogVersion)
	}

	expectPgError(t, pool, `INSERT INTO restaurants (id, slug, name, phone, email, address_line1, city, state, postal_code)
		VALUES ($1, 'pizzaiolo-new-delhi', 'Dup', '+91', 'dup@example.com', 'line', 'city', 'state', '110001')`, []any{newUUID(t)}, "23505")
	expectPgError(t, pool, `INSERT INTO restaurants (id, slug, name, phone, email, address_line1, city, state, postal_code, delivery_fee_paise)
		VALUES ($1, 'negative-fee', 'Bad', '+91', 'a@example.com', 'line', 'city', 'state', '110001', -1)`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO restaurants (id, slug, name, phone, email, address_line1, city, state, postal_code)
		VALUES ($1, 'bad-pin', 'Bad', '+91', 'a@example.com', 'line', 'city', 'state', '11000')`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO restaurants (id, slug, name, phone, email, address_line1, city, state, postal_code, estimated_delivery_minutes)
		VALUES ($1, 'zero-eta', 'Bad', '+91', 'a@example.com', 'line', 'city', 'state', '110001', 0)`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO restaurants (id, slug, name, phone, email, address_line1, city, state, postal_code, catalog_version)
		VALUES ($1, 'zero-version', 'Bad', '+91', 'a@example.com', 'line', 'city', 'state', '110001', 0)`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO restaurants (id, slug, name, phone, email, address_line1, city, state, postal_code, social_links)
		VALUES ($1, 'bad-socials', 'Bad', '+91', 'a@example.com', 'line', 'city', 'state', '110001', '[]'::jsonb)`, []any{newUUID(t)}, "23514")

	// --- Opening hours -----------------------------------------------------
	// Closed day, regular day, and a day that closes at midnight (next day).
	mustExec(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed) VALUES ($1, $2, 0, true)`, newUUID(t), restaurantID)
	mustExec(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed, opens_at, closes_at) VALUES ($1, $2, 1, false, '11:00', '23:00')`, newUUID(t), restaurantID)
	mustExec(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed, opens_at, closes_at) VALUES ($1, $2, 5, false, '11:00', '00:00')`, newUUID(t), restaurantID)

	expectPgError(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed) VALUES ($1, $2, 0, true)`, []any{newUUID(t), restaurantID}, "23505")
	expectPgError(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed) VALUES ($1, $2, 7, true)`, []any{newUUID(t), restaurantID}, "23514")
	expectPgError(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed, opens_at, closes_at) VALUES ($1, $2, 2, true, '11:00', '23:00')`, []any{newUUID(t), restaurantID}, "23514")
	expectPgError(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed, opens_at) VALUES ($1, $2, 3, false, '11:00')`, []any{newUUID(t), restaurantID}, "23514")
	expectPgError(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed, opens_at, closes_at) VALUES ($1, $2, 4, false, '11:00', '11:00')`, []any{newUUID(t), restaurantID}, "23514")
	expectPgError(t, pool, `INSERT INTO opening_hours (id, restaurant_id, day_of_week, is_closed) VALUES ($1, $2, 6, true)`, []any{newUUID(t), newUUID(t)}, "23503")

	// Restaurant delete cascades opening hours.
	mustExec(t, pool, `DELETE FROM restaurants WHERE id = $1`, restaurantID)
	if got := queryInt(t, pool, `SELECT count(*) FROM opening_hours WHERE restaurant_id = $1`, restaurantID); got != 0 {
		t.Errorf("opening_hours after restaurant delete = %d, want 0", got)
	}
}
