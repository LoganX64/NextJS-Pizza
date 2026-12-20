-- M2 T2.2: addresses and restaurant/settings tables.

CREATE TABLE addresses (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    label TEXT NULL,
    recipient_name TEXT NOT NULL,
    phone TEXT NOT NULL,
    line1 TEXT NOT NULL,
    line2 TEXT NULL,
    city TEXT NOT NULL,
    state TEXT NOT NULL,
    postal_code TEXT NOT NULL CHECK (postal_code ~ '^[0-9]{6}$'),
    country TEXT NOT NULL DEFAULT 'IN',
    latitude NUMERIC(9, 6) NULL,
    longitude NUMERIC(9, 6) NULL,
    is_default BOOLEAN NOT NULL DEFAULT false,
    deleted_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_addresses_user_active ON addresses (user_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_addresses_one_default_per_user
    ON addresses (user_id)
    WHERE is_default AND deleted_at IS NULL;

CREATE TABLE restaurants (
    id UUID PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE DEFAULT 'pizzaiolo-new-delhi',
    name TEXT NOT NULL,
    tagline TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL,
    email TEXT NOT NULL,
    address_line1 TEXT NOT NULL,
    address_line2 TEXT NULL,
    city TEXT NOT NULL,
    state TEXT NOT NULL,
    postal_code TEXT NOT NULL CHECK (postal_code ~ '^[0-9]{6}$'),
    country TEXT NOT NULL DEFAULT 'IN',
    latitude NUMERIC(9, 6) NULL,
    longitude NUMERIC(9, 6) NULL,
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    timezone TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    delivery_fee_paise BIGINT NOT NULL DEFAULT 4900 CHECK (delivery_fee_paise >= 0),
    free_delivery_threshold_paise BIGINT NULL DEFAULT 49900
        CHECK (free_delivery_threshold_paise IS NULL OR free_delivery_threshold_paise >= 0),
    min_order_paise BIGINT NOT NULL DEFAULT 0 CHECK (min_order_paise >= 0),
    estimated_delivery_minutes INT NOT NULL DEFAULT 45 CHECK (estimated_delivery_minutes >= 1),
    is_accepting_orders BOOLEAN NOT NULL DEFAULT true,
    tax_inclusive BOOLEAN NOT NULL DEFAULT true,
    social_links JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(social_links) = 'object'),
    catalog_version BIGINT NOT NULL DEFAULT 1 CHECK (catalog_version >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE opening_hours (
    id UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL REFERENCES restaurants (id) ON DELETE CASCADE,
    day_of_week SMALLINT NOT NULL CHECK (day_of_week BETWEEN 0 AND 6),
    is_closed BOOLEAN NOT NULL DEFAULT false,
    opens_at TIME NULL,
    closes_at TIME NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (restaurant_id, day_of_week),
    CHECK (
        (is_closed AND opens_at IS NULL AND closes_at IS NULL)
        OR (
            NOT is_closed
            AND opens_at IS NOT NULL
            AND closes_at IS NOT NULL
            AND opens_at <> closes_at
        )
    )
);
