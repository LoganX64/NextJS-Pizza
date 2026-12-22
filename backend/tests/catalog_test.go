package tests

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestM2CatalogSchemaConstraints(t *testing.T) {
	_, pool := m2Setup(t)

	// --- Categories --------------------------------------------------------
	categoryID := newUUID(t)
	mustExec(t, pool, `INSERT INTO categories (id, slug, name, kind) VALUES ($1, 'all', 'All', 'dynamic')`, categoryID)
	expectPgError(t, pool, `INSERT INTO categories (id, slug, name, kind) VALUES ($1, 'all', 'Again', 'dynamic')`, []any{newUUID(t)}, "23505")
	expectPgError(t, pool, `INSERT INTO categories (id, slug, name, kind) VALUES ($1, 'bad', 'Bad', 'custom')`, []any{newUUID(t)}, "23514")

	// --- Sizes and crusts --------------------------------------------------
	mustExec(t, pool, `INSERT INTO sizes (id, slug, label, price_delta_paise, sort_order) VALUES ($1, 'small', 'Small', 0, 0)`, newUUID(t))
	expectPgError(t, pool, `INSERT INTO sizes (id, slug, label, price_delta_paise) VALUES ($1, 'small', 'Again', 0)`, []any{newUUID(t)}, "23505")
	expectPgError(t, pool, `INSERT INTO sizes (id, slug, label, price_delta_paise) VALUES ($1, 'xl', 'XL', 0)`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO sizes (id, slug, label, price_delta_paise) VALUES ($1, 'large', 'Large', -1)`, []any{newUUID(t)}, "23514")

	mustExec(t, pool, `INSERT INTO crusts (id, slug, label, price_delta_paise, sort_order) VALUES ($1, 'thin', 'Thin', 0, 0)`, newUUID(t))
	expectPgError(t, pool, `INSERT INTO crusts (id, slug, label, price_delta_paise) VALUES ($1, 'thin', 'Again', 0)`, []any{newUUID(t)}, "23505")
	expectPgError(t, pool, `INSERT INTO crusts (id, slug, label, price_delta_paise) VALUES ($1, 'stuffed', 'Stuffed', 0)`, []any{newUUID(t)}, "23514")
	expectPgError(t, pool, `INSERT INTO crusts (id, slug, label, price_delta_paise) VALUES ($1, 'thick', 'Thick', -1)`, []any{newUUID(t)}, "23514")

	// --- Toppings ----------------------------------------------------------
	toppingID := insertTestTopping(t, pool, "cheese")
	expectPgError(t, pool, `INSERT INTO toppings (id, slug, name, price_paise) VALUES ($1, 'cheese', 'Again', 5000)`, []any{newUUID(t)}, "23505")
	expectPgError(t, pool, `INSERT INTO toppings (id, slug, name, price_paise) VALUES ($1, 'ham', 'Ham', -1)`, []any{newUUID(t)}, "23514")

	// --- Products ----------------------------------------------------------
	margherita := validPizza(t, "margherita")
	insertTestProduct(t, pool, margherita)

	pepsi := validBeverage(t, "pepsi")
	insertTestProduct(t, pool, pepsi)
	if got := queryInt(t, pool, `SELECT count(*) FROM products WHERE id = $1 AND is_veg IS NULL AND shape IS NULL`, pepsi.ID); got != 1 {
		t.Errorf("beverage should have null is_veg and shape")
	}

	dessert := validBeverage(t, "sundae")
	dessert.CategoryType = "dessert"
	dessert.Price = 14900
	dessert.IsVeg = pgBool(true)
	insertTestProduct(t, pool, dessert)

	bad := validPizza(t, "negative-price")
	bad.Price = -1
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "pizza-no-veg")
	bad.IsVeg = pgtype.Bool{}
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "pizza-no-shape")
	bad.Shape = pgtype.Text{}
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "pizza-bad-shape")
	bad.Shape = pgText("triangle")
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "salad")
	bad.CategoryType = "salad"
	expectProductError(t, pool, bad, "23514")

	bad = validBeverage(t, "shaped-cola")
	bad.Shape = pgText("round")
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "pop-missing-rank")
	bad.IsPopular = true
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "pop-zero-rank")
	bad.IsPopular = true
	bad.PopularRank = pgInt4(0)
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "non-pop-with-rank")
	bad.PopularRank = pgInt4(1)
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "long-tag")
	bad.IsPopular = true
	bad.PopularRank = pgInt4(10)
	bad.PopularTag = pgText(strings.Repeat("x", 41))
	expectProductError(t, pool, bad, "23514")

	// Unique partial index on popular rank among active products.
	popOne := validPizza(t, "pop-one")
	popOne.IsPopular = true
	popOne.PopularRank = pgInt4(1)
	insertTestProduct(t, pool, popOne)

	popTwo := validPizza(t, "pop-two")
	popTwo.IsPopular = true
	popTwo.PopularRank = pgInt4(1)
	popTwo.PopularTag = pgText("Bestseller")
	expectProductError(t, pool, popTwo, "23505")

	// Soft-deleting the first product frees rank 1.
	mustExec(t, pool, `UPDATE products SET deleted_at = now() WHERE id = $1`, popOne.ID)
	insertTestProduct(t, pool, popTwo)

	popThree := validPizza(t, "pop-three")
	popThree.IsPopular = true
	popThree.PopularRank = pgInt4(1)
	expectProductError(t, pool, popThree, "23505")

	// Recommendation rank rules mirror popular rank rules.
	bad = validPizza(t, "rec-missing-rank")
	bad.IsRecommended = true
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "rec-zero-rank")
	bad.IsRecommended = true
	bad.RecommendationRank = pgInt4(0)
	expectProductError(t, pool, bad, "23514")

	bad = validPizza(t, "non-rec-with-rank")
	bad.RecommendationRank = pgInt4(1)
	expectProductError(t, pool, bad, "23514")

	recOne := validPizza(t, "rec-one")
	recOne.IsRecommended = true
	recOne.RecommendationRank = pgInt4(1)
	insertTestProduct(t, pool, recOne)

	recTwo := validPizza(t, "rec-two")
	recTwo.IsRecommended = true
	recTwo.RecommendationRank = pgInt4(1)
	expectProductError(t, pool, recTwo, "23505")
	mustExec(t, pool, `UPDATE products SET deleted_at = now() WHERE id = $1`, recOne.ID)
	insertTestProduct(t, pool, recTwo)

	recThree := validPizza(t, "rec-three")
	recThree.IsRecommended = true
	recThree.RecommendationRank = pgInt4(1)
	expectProductError(t, pool, recThree, "23505")

	// --- Product category and topping memberships -------------------------
	memberProduct := validPizza(t, "member-product")
	insertTestProduct(t, pool, memberProduct)

	mustExec(t, pool, `INSERT INTO product_categories (product_id, category_id, sort_order) VALUES ($1, $2, 0)`, memberProduct.ID, categoryID)
	expectPgError(t, pool, `INSERT INTO product_categories (product_id, category_id, sort_order) VALUES ($1, $2, 1)`, []any{memberProduct.ID, categoryID}, "23505")
	expectPgError(t, pool, `INSERT INTO product_categories (product_id, category_id, sort_order) VALUES ($1, $2, 0)`, []any{newUUID(t), categoryID}, "23503")

	mustExec(t, pool, `INSERT INTO product_toppings (product_id, topping_id) VALUES ($1, $2)`, memberProduct.ID, toppingID)
	expectPgError(t, pool, `INSERT INTO product_toppings (product_id, topping_id) VALUES ($1, $2)`, []any{memberProduct.ID, toppingID}, "23505")
	expectPgError(t, pool, `INSERT INTO product_toppings (product_id, topping_id) VALUES ($1, $2)`, []any{memberProduct.ID, newUUID(t)}, "23503")

	// Hard-deleting a product cascades memberships and allow-list rows.
	mustExec(t, pool, `DELETE FROM products WHERE id = $1`, memberProduct.ID)
	if got := queryInt(t, pool, `SELECT count(*) FROM product_categories WHERE product_id = $1`, memberProduct.ID); got != 0 {
		t.Errorf("product_categories after product delete = %d, want 0", got)
	}
	if got := queryInt(t, pool, `SELECT count(*) FROM product_toppings WHERE product_id = $1`, memberProduct.ID); got != 0 {
		t.Errorf("product_toppings after product delete = %d, want 0", got)
	}

	// Trigram-indexed name search is usable.
	if got := queryInt(t, pool, `SELECT count(*) FROM products WHERE name ILIKE '%margherita%'`); got != 1 {
		t.Errorf("trigram search matches = %d, want 1", got)
	}
}
