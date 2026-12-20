-- M2 T2.4: authenticated cart, orders, payments and refunds.

CREATE TABLE carts (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE cart_items (
    id UUID PRIMARY KEY,
    cart_id UUID NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products (id),
    size_slug TEXT NULL,
    crust_slug TEXT NULL,
    quantity INT NOT NULL CHECK (quantity > 0 AND quantity <= 20),
    topping_ids JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(topping_ids) = 'array'),
    unit_price_paise BIGINT NOT NULL CHECK (unit_price_paise >= 0),
    customization_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (cart_id, customization_key)
);

CREATE INDEX idx_cart_items_product_id ON cart_items (product_id);

CREATE TABLE cart_item_toppings (
    cart_item_id UUID NOT NULL REFERENCES cart_items (id) ON DELETE CASCADE,
    topping_id UUID NOT NULL REFERENCES toppings (id),
    PRIMARY KEY (cart_item_id, topping_id)
);

CREATE INDEX idx_cart_item_toppings_topping_id ON cart_item_toppings (topping_id);

CREATE TABLE orders (
    id UUID PRIMARY KEY,
    order_number TEXT NOT NULL UNIQUE,
    user_id UUID NOT NULL REFERENCES users (id),
    status TEXT NOT NULL CHECK (status IN (
        'pending_payment',
        'placed',
        'confirmed',
        'preparing',
        'out_for_delivery',
        'delivered',
        'cancelled'
    )),
    payment_status TEXT NOT NULL DEFAULT 'pending' CHECK (payment_status IN (
        'pending',
        'authorized',
        'paid',
        'failed',
        'refunded',
        'partially_refunded'
    )),
    payment_method TEXT NOT NULL DEFAULT 'online' CHECK (payment_method IN ('online')),
    address_snapshot JSONB NOT NULL CHECK (jsonb_typeof(address_snapshot) = 'object'),
    subtotal_paise BIGINT NOT NULL CHECK (subtotal_paise >= 0),
    delivery_fee_paise BIGINT NOT NULL CHECK (delivery_fee_paise >= 0),
    discount_paise BIGINT NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
    tax_paise BIGINT NOT NULL DEFAULT 0 CHECK (tax_paise >= 0),
    total_paise BIGINT NOT NULL CHECK (total_paise >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    special_instructions TEXT NULL CHECK (special_instructions IS NULL OR char_length(special_instructions) <= 500),
    idempotency_key TEXT NULL,
    placed_at TIMESTAMPTZ NULL,
    confirmed_at TIMESTAMPTZ NULL,
    estimated_delivery_at TIMESTAMPTZ NULL,
    delivered_at TIMESTAMPTZ NULL,
    cancelled_at TIMESTAMPTZ NULL,
    cancellation_reason TEXT NULL CHECK (cancellation_reason IS NULL OR char_length(cancellation_reason) <= 500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_orders_user_idempotency_key
    ON orders (user_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
CREATE INDEX idx_orders_user_placed_at ON orders (user_id, placed_at DESC);
CREATE INDEX idx_orders_placed_at ON orders (placed_at DESC);
CREATE INDEX idx_orders_status ON orders (status);
CREATE INDEX idx_orders_payment_status ON orders (payment_status);

CREATE TABLE order_number_counters (
    day DATE PRIMARY KEY,
    last_value INT NOT NULL CHECK (last_value >= 0)
);

CREATE TABLE order_items (
    id UUID PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id UUID NULL REFERENCES products (id) ON DELETE SET NULL,
    product_slug TEXT NOT NULL,
    name_snapshot TEXT NOT NULL,
    image_snapshot TEXT NOT NULL,
    category_snapshot TEXT NOT NULL CHECK (category_snapshot IN ('pizza', 'beverage', 'side', 'dessert')),
    is_veg_snapshot BOOLEAN NULL,
    size_slug TEXT NULL,
    size_label TEXT NULL,
    size_delta_paise BIGINT NOT NULL DEFAULT 0 CHECK (size_delta_paise >= 0),
    crust_slug TEXT NULL,
    crust_label TEXT NULL,
    crust_delta_paise BIGINT NOT NULL DEFAULT 0 CHECK (crust_delta_paise >= 0),
    base_price_paise BIGINT NOT NULL CHECK (base_price_paise >= 0),
    toppings_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(toppings_snapshot) = 'array'),
    unit_price_paise BIGINT NOT NULL CHECK (unit_price_paise >= 0),
    quantity INT NOT NULL CHECK (quantity > 0),
    line_total_paise BIGINT NOT NULL CHECK (line_total_paise >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_order_items_order_id ON order_items (order_id);

CREATE TABLE order_status_history (
    id UUID PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    from_status TEXT NULL CHECK (from_status IS NULL OR from_status IN (
        'pending_payment',
        'placed',
        'confirmed',
        'preparing',
        'out_for_delivery',
        'delivered',
        'cancelled'
    )),
    to_status TEXT NOT NULL CHECK (to_status IN (
        'pending_payment',
        'placed',
        'confirmed',
        'preparing',
        'out_for_delivery',
        'delivered',
        'cancelled'
    )),
    note TEXT NULL CHECK (note IS NULL OR char_length(note) <= 500),
    changed_by_user_id UUID NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_order_status_history_order_created
    ON order_status_history (order_id, created_at);

CREATE TABLE payments (
    id UUID PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('mock')),
    provider_order_id TEXT NULL,
    provider_payment_id TEXT NULL,
    provider_signature TEXT NULL,
    amount_paise BIGINT NOT NULL CHECK (amount_paise >= 0),
    currency CHAR(3) NOT NULL DEFAULT 'INR',
    status TEXT NOT NULL CHECK (status IN (
        'created',
        'authorized',
        'captured',
        'failed',
        'refunded',
        'partially_refunded'
    )),
    method TEXT NULL,
    failure_reason TEXT NULL,
    raw_response JSONB NULL,
    idempotency_key TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_payments_provider_payment_id
    ON payments (provider, provider_payment_id)
    WHERE provider_payment_id IS NOT NULL;
CREATE INDEX idx_payments_order_id ON payments (order_id);
CREATE INDEX idx_payments_provider_order_id ON payments (provider_order_id);

CREATE TABLE refunds (
    id UUID PRIMARY KEY,
    payment_id UUID NOT NULL REFERENCES payments (id),
    order_id UUID NOT NULL REFERENCES orders (id),
    amount_paise BIGINT NOT NULL CHECK (amount_paise > 0),
    reason TEXT NULL,
    provider_refund_id TEXT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'processed', 'failed')),
    created_by_user_id UUID NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    processed_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_refunds_payment_id ON refunds (payment_id);
CREATE INDEX idx_refunds_order_id ON refunds (order_id);
