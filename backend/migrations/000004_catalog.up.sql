-- M2 T2.3: catalog, pricing options and customization tables.

CREATE TABLE categories (
    id UUID PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    image_url TEXT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT true,
    kind TEXT NOT NULL CHECK (kind IN ('dynamic', 'curated')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_categories_active_sort ON categories (is_active, sort_order);

CREATE TABLE products (
    id UUID PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL,
    image_url TEXT NOT NULL,
    category_type TEXT NOT NULL CHECK (category_type IN ('pizza', 'beverage', 'side', 'dessert')),
    base_price_paise BIGINT NOT NULL CHECK (base_price_paise >= 0),
    is_veg BOOLEAN NULL,
    shape TEXT NULL CHECK (shape IN ('round', 'square')),
    is_available BOOLEAN NOT NULL DEFAULT true,
    is_popular BOOLEAN NOT NULL DEFAULT false,
    popular_rank INT NULL CHECK (popular_rank IS NULL OR popular_rank >= 1),
    popular_tag TEXT NULL CHECK (popular_tag IS NULL OR char_length(popular_tag) <= 40),
    is_recommended BOOLEAN NOT NULL DEFAULT false,
    recommendation_rank INT NULL CHECK (recommendation_rank IS NULL OR recommendation_rank >= 1),
    sort_order INT NOT NULL DEFAULT 0,
    deleted_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (
        (category_type = 'pizza' AND is_veg IS NOT NULL AND shape IS NOT NULL)
        OR (category_type <> 'pizza' AND shape IS NULL)
    ),
    CHECK (
        (is_popular AND popular_rank IS NOT NULL)
        OR (NOT is_popular AND popular_rank IS NULL)
    ),
    CHECK (
        (is_recommended AND recommendation_rank IS NOT NULL)
        OR (NOT is_recommended AND recommendation_rank IS NULL)
    )
);

CREATE INDEX idx_products_category_available ON products (category_type, is_available);
CREATE INDEX idx_products_popular ON products (is_popular, popular_rank);
CREATE INDEX idx_products_recommended ON products (is_recommended, recommendation_rank);
CREATE UNIQUE INDEX idx_products_unique_popular_rank
    ON products (popular_rank)
    WHERE is_popular AND deleted_at IS NULL;
CREATE UNIQUE INDEX idx_products_unique_recommendation_rank
    ON products (recommendation_rank)
    WHERE is_recommended AND deleted_at IS NULL;
CREATE INDEX idx_products_name_trgm ON products USING GIN (name gin_trgm_ops);
CREATE INDEX idx_products_description_trgm ON products USING GIN (description gin_trgm_ops);

CREATE TABLE product_categories (
    product_id UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    category_id UUID NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, category_id)
);

CREATE INDEX idx_product_categories_category_sort
    ON product_categories (category_id, sort_order);

CREATE TABLE sizes (
    id UUID PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE CHECK (slug IN ('small', 'medium', 'large')),
    label TEXT NOT NULL,
    price_delta_paise BIGINT NOT NULL CHECK (price_delta_paise >= 0),
    sort_order INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE crusts (
    id UUID PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE CHECK (slug IN ('thin', 'thick')),
    label TEXT NOT NULL,
    price_delta_paise BIGINT NOT NULL CHECK (price_delta_paise >= 0),
    sort_order INT NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE toppings (
    id UUID PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    image_url TEXT NULL,
    price_paise BIGINT NOT NULL CHECK (price_paise >= 0),
    is_veg BOOLEAN NULL,
    is_available BOOLEAN NOT NULL DEFAULT true,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE product_toppings (
    product_id UUID NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    topping_id UUID NOT NULL REFERENCES toppings (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (product_id, topping_id)
);

CREATE INDEX idx_product_toppings_topping_id ON product_toppings (topping_id);
