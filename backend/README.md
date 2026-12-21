# Pizzaiolo Backend

Go + Gin + PostgreSQL API for the Pizzaiolo Next.js storefront.

## Documentation

| Document | Purpose |
| --- | --- |
| [`../plan.md`](../plan.md) | Full plan: architecture, DB schema, endpoint catalog, phases and decisions |
| [`docs/openapi.yaml`](docs/openapi.yaml) | **API contract (source of truth)** — OpenAPI 3.1, 88 operations, 132 schemas |
| [`docs/decisions.md`](docs/decisions.md) | Decision log (D1–D95) with rationale, alternatives and change process |
| [`docs/API_CHANGELOG.md`](docs/API_CHANGELOG.md) | Contract versioning rules and change history |
| [`.env.example`](.env.example) | Every environment variable the server reads |
| [`../README.md`](../README.md) | Frontend README |

Interactive docs are served by the API: `/docs` (Swagger UI) and `/redoc` are unauthenticated only when `APP_ENV != production` from the embedded `openapi.yaml` and self-contained assets (no CDN); production returns `404` (D87). `/docs`, `/redoc` and the env-gated `/metrics` (D88) are outside `openapi.yaml` (D95).

## Validate the contract

From the repository root:

```bash
npx --yes @redocly/cli@latest lint backend/docs/openapi.yaml --config backend/docs/redocly.yaml
```

Expected: `Your API description is valid.` with zero warnings.

Operation count check (requires Python + PyYAML):

```bash
python -c "import yaml; d=yaml.safe_load(open('backend/docs/openapi.yaml', encoding='utf-8')); ops=[(m.upper(),p) for p,v in d['paths'].items() for m in v if m in ('get','post','put','patch','delete')]; print(len(ops), 'operations')"
```

Expected: `88 operations`.

## Local setup

Prerequisites: Go 1.25, PostgreSQL 16 installed locally, Docker (for Redis).

Create the databases once (as a PostgreSQL superuser):

```sql
CREATE USER pizzaiolo WITH PASSWORD 'pizzaiolo';
CREATE DATABASE pizzaiolo OWNER pizzaiolo;
CREATE DATABASE pizzaiolo_test OWNER pizzaiolo;
```

Then:

```bash
cd backend
cp .env.example .env              # then edit secrets
docker compose up -d redis        # Redis for rate limiting
go run ./cmd/migrate up           # apply migrations (dev also auto-applies when AUTO_MIGRATE=true)
go run ./cmd/seed                 # idempotent catalog/restaurant/admin seed (see below)
go run ./cmd/api                  # http://localhost:8080
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
```

### Seeding

`go run ./cmd/seed` reads the committed `seeds/catalog.json` snapshot (exported from `client-ui/src/data/menu.ts` via `node backend/scripts/export-menu.mjs`, Node 22) and upserts by slug in a single transaction. It seeds the restaurant settings and weekly opening hours, 7 categories (including ordered curated memberships), 3 sizes, 2 crusts, 3 toppings, and the menu products (16 pizzas, 6 beverages, 4 desserts; prices in paise = `menu.ts` × 100), with `Asia/Kolkata` as the restaurant timezone and `catalog_version` starting at 1. No `product_toppings` rows are created, so every available topping is allowed on every pizza. Re-running updates rows in place without changing IDs or duplicating data.

- **Bootstrap admin:** `ADMIN_EMAIL` / `ADMIN_PASSWORD` create an admin user only when that email does not exist. If the email already exists, its role and password are left unchanged and a warning is logged.
- **Smoke customer:** when both `SMOKE_EMAIL` and `SMOKE_PASSWORD` are set (they must be set together), the seed creates or updates a verified `customer` with those credentials for the M12 smoke test. Setting `SMOKE_*` or `SEED_DEMO_DATA=true` with `APP_ENV=production` is refused.
- **Demo orders:** `SEED_DEMO_DATA=true` (non-production only) creates/verifies `demo@pizzaiolo.local` with a random password and up to three idempotent demo orders (`PZ20261125-001`, `PZ20261128-002`, `PZ20261201-001`) attached to that customer and built only from real seeded products (the `orders.ts` “Garlic Bread” and “Coke” are skipped). Existing demo orders are skipped on re-run.

### Authentication (M3)

- **Email OTP:** `POST /api/v1/auth/register` creates an unverified customer and emails a 6-digit code (10-minute expiry, stored as SHA-256; max 5 attempts). No session is issued. `POST /api/v1/auth/verify-email` marks the email verified and returns the first session. `POST /api/v1/auth/resend-verification` always returns generic `202` with a 60-second cooldown and 5/hour/email cap; unverified login returns `403 EMAIL_NOT_VERIFIED` and follows the same resend rules.
- **Sessions:** login/verify/refresh set the HttpOnly `refresh_token` cookie (`Path=/api/v1/auth`, `SameSite=Lax` locally, `None` when configured cross-site, `Secure` in production); `X-Client-Type: native` returns `refreshToken` in JSON instead. Refresh rotates tokens within a family without extending the absolute 30-day (`rememberMe=true`) / 7-day expiry; replaying a revoked token revokes the family (`401 TOKEN_REUSED`). Logout revokes the family and clears the cookie. `GET/DELETE /api/v1/auth/sessions[/:sessionId]` list and revoke active families.
- **Password reset/change:** `POST /api/v1/auth/forgot-password` is generic `202` (3/hour/email) and emails `${SITE_URL}/reset-password?token=...`; reset tokens live 1 hour and are single-use. Reset revokes all sessions; `POST /api/v1/auth/change-password` requires the current password and revokes all other sessions while keeping the caller's cookie family.
- **Rate limits & RBAC:** Redis limits (fail-open if Redis is down) are configured by `RATE_LIMIT_LOGIN_IP_RPM` (10), `RATE_LIMIT_LOGIN_EMAIL_RPM` (5), `RATE_LIMIT_REGISTER_IP_PER_HOUR` (5), `RATE_LIMIT_FORGOT_EMAIL_PER_HOUR` (3), `RATE_LIMIT_VERIFY_IP_RPM` (10), plus the resend cooldown and `OTP_MAX_RESENDS_PER_WINDOW` (5 per `OTP_RESEND_WINDOW`, default 1h) and the 5-attempt OTP cap. `RequireAuth` reloads the user row on every request and rejects blocked/deleted accounts; `RequireRole` guards admin routes. All `/api/v1/cart*` and `/api/v1/orders*` routes are registered inside `RequireAuth`.
- **Notifications & housekeeping:** `internal/notify` provides `Notifier` (`SendVerificationOTP`, `SendPasswordReset`); the development log driver logs only template/byte metadata, never recipients, codes, links or body text. The API runs auth cleanup on startup and hourly (`WithCleanupInterval`, default 1h): it removes expired/consumed OTPs and used/expired action tokens and caps active OTPs to the newest per user/purpose. Configurable via `OTP_TTL`, `OTP_MAX_ATTEMPTS`, `OTP_RESEND_COOLDOWN`, `OTP_RESEND_WINDOW`, `OTP_MAX_RESENDS_PER_WINDOW`, `PASSWORD_RESET_TTL`, `REFRESH_TOKEN_TTL_REMEMBER`, `REFRESH_TOKEN_TTL_DEFAULT`, `JWT_ACCESS_TTL`, `COOKIE_SECURE`, `COOKIE_DOMAIN`, `COOKIE_SAME_SITE` and `AVATAR_KEYS`.

### Customer account (M4)

- **Profile & preferences:** `GET/PATCH /api/v1/users/me` and `PATCH /api/v1/users/me/preferences` require a Bearer token. Updates are partial and strictly decoded (unknown fields such as `email`/`role` → `400`); `fullName` is trimmed, `phone` normalizes to E.164 (`+91…`, explicit null/empty clears), `gender` accepts `male`/`female`/`other` or null, `avatarKey` must be in `AVATAR_KEYS` (no upload endpoint; `POST /users/me/avatar` is retired/404), and changing gender never overwrites the stored avatar (D37). Preferences cover `notificationsEnabled` and `language` (`english`/`hindi`/`marathi`).
- **Account deletion:** `DELETE /api/v1/users/me {password}` verifies the current password (`400` if wrong/missing), then revokes all refresh families and soft-deletes in one transaction: `deleted_at` set, email anonymized to `deleted+<uuid>@invalid.local`, `full_name` set to `Deleted user`, phone/gender cleared, avatar reset to `neutral-default`; orders remain. Old access/refresh tokens and login fail, and the original email can be registered again immediately.
- **Addresses:** `GET/POST /api/v1/addresses`, `GET/PATCH/DELETE /api/v1/addresses/:id`, `PUT /api/v1/addresses/:id/default` are authenticated and ownership-scoped (`404` for foreign/unknown/invalid IDs). Validation requires recipient name, normalized phone, line1, city, state and exactly 6-digit PIN with optional label/line2/country(default `IN`)/lat-lng; only Delhi addresses are serviceable (`state` Delhi/New Delhi case-insensitive and PIN prefix `110`, otherwise `422 DELIVERY_AREA_NOT_SERVICEABLE` after 400 field errors — D59). Per-user transactions serialize mutations: max 5 active addresses (`409 CONFLICT`), first address is default, default swaps are atomic, deleting/clearing the default promotes the oldest remaining address, and deletes are soft (`204`).

### Public catalog (M5)

- **Endpoints:** unauthenticated `GET /api/v1/site/config`, `/menu/categories`, `/menu/products`, `/menu/products/:slug`, `/menu/popular`, `/menu/recommendations`, `/menu/toppings` and `/menu/options`, all backed by PostgreSQL via `internal/catalog` with no new migrations/queries.
- **Site config:** restaurant identity/contact/address/currency/timezone, nullable coordinates, social links, delivery fee/threshold, min order, ETA, accepting flag, weekly opening hours (Sunday–Saturday labels, null times when closed) and `isOpenNow` computed in the restaurant IANA timezone including overnight/next-day closing.
- **Menu reads:** active categories in display order; products default to `category=all`, `sort=popular`, `availableOnly=true`, page 1, limit 50 (max 100), with dynamic (`all`, `veg`, `non-veg`, `beverages`, `desserts`) and curated categories, diet/search/availability filters and deterministic sorting/pagination; `q` is trimmed and must be 2–120 characters (case-insensitive substring over name + description). Product detail returns active sizes/crusts and available toppings for pizzas, empty customization for beverages/desserts, `allowedToppingIds` (all available unless `product_toppings` restricts it), keeps unavailable products at `200` with `isAvailable:false`, and returns `404` only for unknown/soft-deleted slugs. Popular supports `diet=all|veg|non-veg`; recommendations return available `isRecommended` products deterministically (popular first by rank, then category type/sort order), accept comma-separated/repeated `exclude` slugs or case-insensitive UUIDs and `limit` 1–12 (default 6); toppings/options return available toppings and active sizes/crusts.
- **Caching:** every public read returns a strong quoted `ETag` derived from `restaurants.catalog_version` and the response body plus `Cache-Control: public, max-age=60, stale-while-revalidate=300`; matching `If-None-Match` (exact, weak, list, `*`) returns an empty-body `304` with the same headers. Version bumps and catalog/settings changes rotate ETags; error responses do not advertise public caching.

### Pricing & cart (M6)

- **Pricing engine (`internal/pricing`):** pure deterministic snapshot engine with all money in integer paise and no client-supplied prices. Pizzas require size + crust and price as `base + size delta + crust delta + topping prices`; beverages/desserts forbid size/crust/toppings and use base price. Product refs accept slug or case-insensitive UUID, topping refs UUID or slug; duplicate toppings are deduped before the max-10 limit; quantity is 1–20. Validation aggregates `items[i]`-prefixed details and takes precedence over unavailability. Unavailable lines are priced but excluded from totals; subtotal 0 yields delivery fee 0; delivery is free when the threshold is set and subtotal ≥ threshold; discount and tax are 0; totals = subtotal + delivery − discount + tax. Shortfalls (`amountToMinOrderPaise`, `amountToFreeDeliveryPaise`) are computed; below-minimum is never an engine error.
- **Quote endpoint:** unauthenticated `POST /api/v1/pricing/quote` (#35) accepts 1–50 items with strict JSON decoding (unknown fields such as client prices → `400 invalid request body`; optional `couponCode`/`address` are accepted and ignored). An unavailable/deleted product returns `409 PRODUCT_UNAVAILABLE` with `items[i]` details; an unavailable topping or inactive option returns `200` with the line `isAvailable:false`, `unavailableReason` and excluded totals. Summary includes currency, subtotal, delivery fee, discount 0, tax 0, total, nullable `freeDeliveryThresholdPaise`, `amountToFreeDeliveryPaise`, `minOrderPaise`, `amountToMinOrderPaise` and `estimatedDeliveryMinutes`. Below-minimum quotes return `200` with the shortfall.
- **Authenticated cart:** `GET/DELETE /api/v1/cart`, `POST /api/v1/cart/items`, `PATCH/DELETE /api/v1/cart/items/:itemId` (#36–#40) live behind `RequireAuth` and return `Cache-Control: no-store`. `GET /cart` never creates a cart row (absent cart → `id:null`, empty arrays, snapshot restaurant config and current `updatedAt`); the first successful add creates it. Add accepts optional quantity (default 1), canonicalizes product/size/crust/topping refs, dedupes toppings, rejects >10 distinct toppings, merges identical configurations via deterministic `customization_key` (merged quantity >20 → `400`), enforces 50 distinct lines (51st → `409 CONFLICT`) and rejects unavailable/deleted products, unavailable toppings or inactive options with `409 PRODUCT_UNAVAILABLE` without creating a cart. `PATCH` requires quantity 0–20 (`0` removes) and refreshes the persisted unit price; `DELETE /cart/items/:itemId` returns the updated cart; `DELETE /cart` clears items idempotently (`204`) and keeps the cart row. Malformed/foreign/unknown item IDs return `404 NOT_FOUND`.
- **Live pricing & warnings:** every cart response re-prices all lines from one snapshot. Unavailable lines remain in `items` with `isAvailable:false`, `unavailableReason` and non-null `warnings` (`{code,itemId,message}`), are counted in `itemCount`, excluded from totals, and stay editable/removable. Items are ordered `created_at ASC, id ASC`; exact `Cart`/`CartItem` key sets match `docs/openapi.yaml`.
- **Concurrency & rate limit:** all cart writes run in a transaction serialized per user via `LockUserByID`, so concurrent identical adds merge into one line and concurrent distinct adds never exceed 50 lines. New `RATE_LIMIT_CART_USER_RPM` (default 60) applies per-user Redis rate limiting (`user:<uuid>`, IP fallback) after `RequireAuth`; exceeding it returns `429 RATE_LIMITED` with `Retry-After` without affecting other users; Redis failures fail open.

### Orders (M7)

- **Endpoints (behind `RequireAuth`, `Cache-Control: no-store`):** `POST /api/v1/orders` (#42 checkout), `GET /api/v1/orders` (#43 history), `GET /api/v1/orders/active` (#44), `GET /api/v1/orders/:idOrNumber` (#45 detail), `GET /api/v1/orders/:idOrNumber/tracking` (#46), `POST /api/v1/orders/:idOrNumber/cancel` (#47) and `POST /api/v1/orders/:idOrNumber/reorder` (#49). `:idOrNumber` accepts an order UUID or `PZYYYYMMDD-NNN`; malformed/unknown refs and orders owned by another customer (including for admins acting as non-owner) return `404 NOT_FOUND` `"order not found"`.
- **Checkout:** strict JSON body (unknown fields, malformed JSON or trailing values → `400 VALIDATION_ERROR` `"invalid request body"`). Exactly one of `addressId` (owned, active saved address; malformed/foreign/unknown/soft-deleted → `404 NOT_FOUND` `"address not found"`) or inline `deliveryAddress`; neither/both → `400` field details. `paymentMethod` must be `"online"` (COD and other methods → `400 paymentMethod|must be online`); `items` is 1–50 lines priced by the authoritative pricing engine snapshot inside one transaction; `specialInstructions` max 500 chars; `couponCode` accepted and ignored. Restaurant `is_accepting_orders=false` → `503 SERVICE_UNAVAILABLE` `"The restaurant is currently closed."`; with `SCHEDULE_ENFORCEMENT=true` (default false) the same `503` blocks checkout outside opening hours via `catalog.IsOpenNow`. Inline addresses are validated first (`400` field details before serviceability), then Delhi-only serviceability is enforced for inline and saved addresses (`422 DELIVERY_AREA_NOT_SERVICEABLE` `"delivery is only available within Delhi"` with `state` and/or `postalCode` details). Below-minimum totals → `422 MIN_ORDER_NOT_MET` `"minimum order value not met"`; currently unavailable/deleted products, unavailable toppings or inactive options → `409 PRODUCT_UNAVAILABLE` with `items[i]` details and full rollback (no partial order/items/payment/history/number-counter rows). Success writes the order in `pending_payment`/`payment_status='pending'`/`payment_method='online'` with appended address, item, topping and price snapshots, opens history at `pending_payment`, and creates one mock payment (`provider='mock'`, `status='created'`); `placedAt`, `confirmedAt`, `estimatedDeliveryAt`, `deliveredAt` and `cancelledAt` are all `null`. Returns `201 {data:{order, payment}}`.
- **Numbering & idempotency:** the order number `PZYYYYMMDD-NNN` is incremented transactionally from `order_number_counters` for the restaurant timezone (`Asia/Kolkata`) calendar date, so the daily sequence resets at local midnight (D53). Optional `Idempotency-Key` header is trimmed (blank → absent, >255 runes → `400`); keys are scoped per user and honoured for 24 hours: a replay returns the same order and original payment without writing, while keys older than 24 hours for that user are cleared before a new checkout creates a new order. Without a key every successful checkout creates a new order.
- **History, active & detail:** `GET /orders` returns own orders newest first (`created_at DESC, id DESC`) with `status=all|active|pending_payment|placed|confirmed|preparing|out_for_delivery|delivered|cancelled` (blank/absent = all; `active` = any non-terminal status), `page` ≥ 1 and `limit` 1–100 (defaults 1/20). Invalid status/page/limit values aggregate `400 VALIDATION_ERROR` details. Summary rows match OpenAPI `OrderSummary`: `id`, `orderNumber`, `status`, `paymentStatus`, `placedAt`, `deliveredAt`, `itemsPreview`, `extraCount`, `itemCount`, `totalPaise`, `currency`, `primaryImageUrl` and `createdAt`. `GET /orders/active` returns `{data: <newest non-terminal own order>}` or `{data: null}`. `GET /orders/:idOrNumber` returns the full order for its owner or any admin, except unpaid `pending_payment` orders are customer-only and return `404` to admins (D61).
- **Tracking:** `GET /orders/:idOrNumber/tracking` is owner-only and returns `{orderNumber, status, statusLabel, estimatedDeliveryAt, steps, history}`. Status labels: `Pending Payment` (`pending_payment`), `Order Placed` (`placed`/`confirmed`), `Preparing`, `On the Way`, `Delivered`, `Cancelled`. Steps (`order_placed`, `preparing`, `on_the_way`, `delivered`) report `pending`/`active`/`done` with `completedAt` only on `done` steps; cancelled orders show no active step and mark `order_placed` done only if the order was placed. Timestamps come from order columns or the earliest matching history rows (`preparing`, `out_for_delivery`, `cancelled`), and `estimatedDeliveryAt` is always the stored placement value (or `null` before placement).
- **Cancel:** optional JSON body `{reason?}` (absent/blank body or `{}`/`{"reason":null}` → `null`; trimmed non-empty reason stored, max 500 runes, over-long → `400 VALIDATION_ERROR` detail `reason|must be at most 500 characters`; malformed/unknown/trailing JSON → `400` `"invalid request body"` without writes). Allowed only in `pending_payment`, `placed` or `confirmed`; any other status (`preparing`, `out_for_delivery`, `delivered`, already `cancelled`) returns `422 INVALID_STATE` `"order cannot be cancelled in its current state"` and writes nothing. Cancelling `pending_payment` only cancels the order (payment stays `created`/order payment status `pending`, no refund). Cancelling a paid order in `placed`/`confirmed` sets order `payment_status='refunded'`, payment `status='refunded'`, and creates one full `processed` mock refund (amount = captured payment = order total, `providerRefundId` `"mock_refund_<uuid>"`, `processedAt` set, `createdByUserId` caller, `reason` = normalized reason). The order is marked `cancelled` with `cancelledAt`, stored reason, history row, event and unchanged `placedAt`/`estimatedDeliveryAt`.
- **Reorder:** `POST /orders/:idOrNumber/reorder` works for any owned order regardless of status (D56), rebuilds cart lines from the historical order's product/size/crust/topping references using the live pricing snapshot (current prices/availability), merges into the caller's existing cart via deterministic `customization_key` with merged quantity capped at 20, and keeps unrelated existing cart lines. Unavailable/deleted/inactive lines are skipped and returned in `warnings` (`{code, itemId: orderItemId, message}`): `PRODUCT_UNAVAILABLE` for unavailable/soft-deleted/missing products, `TOPPING_UNAVAILABLE` for unavailable/missing topping references, `OPTION_UNAVAILABLE` for missing/inactive size or crust references. If no line from the order is available → `409 CONFLICT` `"no items from this order are currently available"`; if adding new distinct lines would exceed 50 cart lines → `409 CONFLICT` `"cart cannot contain more than 50 distinct items"` (full rollback). Success returns `200` cart with existing `warnings` semantics.
- **State machine & events:** shared `TransitionOrder(ctx, tx, orderID, toStatus, actorID, note)` in `internal/orders/state.go` enforces `pending_payment → placed | cancelled`, `placed → confirmed | cancelled`, `confirmed → preparing | cancelled`, `preparing → out_for_delivery`, `out_for_delivery → delivered`; `delivered` and `cancelled` are terminal. It sets `placedAt`/`confirmedAt`/`deliveredAt`/`cancelledAt` on entering a status, computes `estimated_delivery_at = placed_at + estimated_delivery_minutes` once at placement and never recalculates it, appends an `order_status_history` row and returns an `order.status_changed` `OrderEvent` (with actor/note/from/to timestamps). Cancellation uses the same transition and emits its event after commit; a default metadata-only `EventSink` logs events and tests can inject sinks with `orders.WithEventSink`. `orders.WithClock` injects the clock for numbering/ETA tests.

Other commands:

```bash
go build -o bin/api ./cmd/api
go vet ./...
go test ./...
go test -race ./...               # requires CGO and a C compiler
golangci-lint run ./...           # golangci-lint v2, config in .golangci.yml
sqlc generate                     # after changing queries/schema
go run ./cmd/migrate version
go run ./cmd/migrate down         # roll back one migration
go run ./cmd/migrate down all     # roll back all migrations
node scripts/export-menu.mjs      # re-export seeds/catalog.json from client-ui/src/data/menu.ts (Node 22)
```

Required before the server will start: `DATABASE_URL`, `REDIS_URL`, `JWT_SECRET` (≥ 32 chars), `MOCK_WEBHOOK_SECRET` (≥ 16 chars), `ADMIN_EMAIL` and `ADMIN_PASSWORD` (≥ 8 chars). `REDIS_URL` is required config, but the API fails open if Redis is down. In production the server also requires HTTPS `SITE_URL` and `CORS_ALLOWED_ORIGINS`, `COOKIE_SECURE=true`, `EMAIL_DRIVER=resend` with `RESEND_API_KEY` or `smtp` with `SMTP_HOST`, non-placeholder secrets, `AUTO_MIGRATE=false`, `SEED_DEMO_DATA=false`, and no `SMOKE_EMAIL`/`SMOKE_PASSWORD`. Payments use the mock provider only (`PAYMENT_PROVIDER=mock`, `MOCK_PUBLIC_KEY_ID`, `MOCK_WEBHOOK_SECRET`) and need no live gateway credentials. `internal/config` validates all values and fails fast with a combined error. CORS accepts exact origins only in `CORS_ALLOWED_ORIGINS` (`*` fails startup) and `TRUSTED_PROXIES` controls client-IP extraction for rate limiting (D90). In development a local `.env` is loaded without overriding OS environment variables; other environments read only the process environment.

Tests use `TEST_DATABASE_URL` and `TEST_REDIS_URL`. The test database name must end in `_test` and the Redis URL must select a database index greater than 0; the test harness refuses anything else and flushes that dedicated Redis database. Defaults are `postgres://pizzaiolo:pizzaiolo@localhost:5432/pizzaiolo_test?sslmode=disable` and `redis://localhost:6379/15`. CI runs against `postgres:16` + `redis:7` service containers.

## Tooling choices

- **No task runner:** plain `go` commands above, no Makefile or task runner. CI (`.github/workflows/backend-ci.yml`) runs `go vet ./...`, `go test -race ./...` and `go build -o bin/api ./cmd/api` on push to `main` and on PRs with `postgres:16` + `redis:7` service containers.
- **Lint & format:** `golangci-lint` v2 (`golangci-lint run ./...`, config in `.golangci.yml`) and `gofmt`.
- **sqlc:** SQL in `queries/`, config in `sqlc.yaml`, generated code committed in `db/sqlc`.
- **golang-migrate:** embedded migrations, `cmd/migrate up|down|version`; auto-apply only in development.
- **UUID v7:** all IDs generated in Go (`github.com/google/uuid`); tables have no UUID default.
- **Redis:** Docker Compose in development, service container in CI; rate limiter fails open.

## Project layout

```text
backend/
├── cmd/
│   ├── api/                 # HTTP entrypoint
│   ├── migrate/             # golang-migrate up/down/version
│   └── seed/                # idempotent catalog/restaurant/admin/demo seed
├── internal/                # config, database, httpserver, logging, ratelimit,
│                            # redisclient, response, testutil (+ auth, account,
│                            # address, catalog, notify, seed, pricing, cart, orders)
├── migrations/              # numbered up/down SQL (embedded)
├── queries/ + db/sqlc/      # sqlc sources and generated code
├── seeds/                   # catalog.json snapshot + embedded export
├── scripts/                 # export-menu.mjs (menu.ts → catalog.json)
├── tests/                   # integration tests
├── docs/                    # openapi.yaml, decisions.md, API_CHANGELOG.md, redocly.yaml
├── docker-compose.yml       # redis (dev); optional api profile
├── Dockerfile               # multi-stage, non-root runtime
├── sqlc.yaml
└── .env.example
```

## API conventions (must hold for every module)

- **Base URL:** `http://localhost:8080`; business routes under `/api/v1`; probes at `/healthz`, `/readyz`. Non-API routes: `/docs` + `/redoc` only when `APP_ENV != production` (`404` in production, embedded assets, unauthenticated; D87) and `GET /metrics` only when `METRICS_ENABLED=true` (optional `METRICS_TOKEN` Bearer; D88). These ops routes are not in OpenAPI (D95).
- **Hardening & ops:** every response sends `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`; API CSP is `default-src 'none'; frame-ancestors 'none'` (non-prod docs HTML gets its own asset-friendly policy); HSTS only in production over HTTPS; `Cache-Control: no-store` on auth/user/address/cart/order/payment/contact/admin responses while public catalog keeps ETag caching (D92). Slow DB queries log at `WARN` above `DB_SLOW_QUERY_MS` (default 500 ms, 0 disables) with normalized statement + duration only, never bind args; logs omit `Authorization`/`Cookie` headers, bodies, tokens, passwords, OTPs, emails and phones; `/readyz` checks PostgreSQL only (Redis stays fail-open, D89). CORS allows exact origins only with `Vary: Origin` (`*` rejected at startup) and uses `TRUSTED_PROXIES` for client IP (D90).
- **Money:** integer paise (INR). `₹299` → `29900`. No floats anywhere.
- **Timestamps:** ISO-8601 UTC strings.
- **Errors:** `{"error":{"code":"VALIDATION_ERROR","message":"...","details":[...],"requestId":"..."}}` (`details` and `requestId` omitted when empty). Codes: `VALIDATION_ERROR`, `UNAUTHENTICATED`, `EMAIL_NOT_VERIFIED`, `INVALID_CODE`, `FORBIDDEN`, `NOT_FOUND`, `CONFLICT`, `PRODUCT_UNAVAILABLE`, `PRICE_CHANGED`, `MIN_ORDER_NOT_MET`, `DELIVERY_AREA_NOT_SERVICEABLE`, `INVALID_STATE`, `RATE_LIMITED`, `TOKEN_REUSED`, `INTERNAL_ERROR`, `SERVICE_UNAVAILABLE`, `METHOD_NOT_ALLOWED`, `PAYLOAD_TOO_LARGE`.
- **Pagination:** `page` (1-based) + `limit`; response `meta: {page, limit, total, totalPages}`.
- **Auth:** `Authorization: Bearer <accessToken>` on all cart/order/user/address/admin routes; refresh token in an HttpOnly `refresh_token` cookie (rotated, absolute 30/7-day expiry). `refreshToken` appears in JSON only for `X-Client-Type: native`.
- **Avatars & uploads:** preset avatar keys only (`users.avatar_key` from `AVATAR_KEYS`); the API never accepts or serves image bytes. There is no image upload endpoint at all: user avatar upload (#19) and admin content upload (#81) are retired; product/category/topping `imageUrl` fields are static paths or external URLs (D36/D84).
- **Email verification:** registration and unverified login send a 6-digit OTP (10-minute expiry). `POST /auth/verify-email {email, code}` returns the first session; unverified login returns `403 EMAIL_NOT_VERIFIED`. Afterwards login is email + password only.
- **Pricing:** the server is authoritative. Clients may display local estimates, but `/api/v1/pricing/quote` decides totals and checkout re-prices every line. Quotes include `minOrderPaise`/`amountToMinOrderPaise`; below-minimum checkout returns `422 MIN_ORDER_NOT_MET`.
- **Product refs:** UUID or slug.
- **Admin:** `/api/v1/admin/*`, bearer token with `role=admin`.
- **Ordering:** login is mandatory. No guest cart, guest checkout, cart merge or public order tracking exists. Only Delhi delivery addresses are serviceable (`state` Delhi/New Delhi and PIN starting `110`, otherwise `422 DELIVERY_AREA_NOT_SERVICEABLE`). Every order is paid upfront through the mock provider (`paymentMethod=online`, no COD): checkout creates a `pending_payment` order plus a payment record; the order becomes `placed` only after mock payment capture (`POST /orders/:idOrNumber/payments` then `/verify`, or the signed mock webhook). Only paid orders are visible/actionable to admins; unpaid `pending_payment` orders are customer-only (admin list excludes them, admin detail returns `404`). Optional `Idempotency-Key` replays the same order/intent for 24 h. `PZYYYYMMDD-NNN` uses the `Asia/Kolkata` date and resets at local midnight; `estimatedDeliveryAt` is computed once when payment capture moves the order to `placed` and never recalculated. Cancellation is allowed only in `pending_payment`, `placed` or `confirmed` (optional reason max 500 chars); cancelling a paid order in `placed`/`confirmed` immediately issues a full mock refund, while cancel in `pending_payment` issues none; cancellation/refund once `preparing`/`out_for_delivery`/`delivered` is refused with no refund. Admin refunds (#60) are immediate under mock, full remaining by default or partial up to the remaining captured amount, allowed only before preparation (`422` otherwise). Reorder works for any owned order and reports skipped unavailable items in `warnings`.
- **Payments:** `PaymentGateway` interface with only the `mock` provider in MVP (real gateways deferred). Mock intents return a placeholder `publicKeyId`; mock verification checks matching `providerOrderId` + non-empty `providerPaymentId` and ignores `signature`; webhooks use `POST /api/v1/payments/webhook/mock` with `X-Webhook-Signature` (HMAC-SHA256 over the raw body with `MOCK_WEBHOOK_SECRET`). Payment status is tracked separately from order status; admin `#59` is manual payment-status reconciliation only and never creates a refund.
- **Contact:** `POST /contact` requires a subject from the whitelist `General enquiry`, `Order support`, `Catering & events`, `Feedback`, `Partnership` (matched case-insensitively, stored canonical; unknown → `400 VALIDATION_ERROR`), stores sender IP, is rate-limited to 5/min/IP, and enqueues a best-effort acknowledgement email after commit. Admin `#87` allows free status changes among `new`/`read`/`replied`/`closed`; `#88` sends the reply email best-effort async and always sets `status="replied"` + `repliedAt` (even if delivery later fails); admin contact mutations are audit-logged.
- **Notifications:** `EMAIL_DRIVER` selects `log` (dev/test sink), `resend` or `smtp`. Transactional auth, order and refund emails (payment captured/placed, out for delivery, delivered, cancelled + refund, processed refunds, contact acknowledgement/reply) are always sent regardless of `notificationsEnabled`; the flag gates optional/marketing emails only. Events are enqueued after DB commit to a bounded async worker; delivery failures are logged and never roll back the request (best-effort, no durable outbox in MVP).
- **Admin operations:** dashboard `range` uses `Asia/Kolkata` calendar boundaries (`today` = 00:00 IST→now, `7d`/`30d` = last 7/30 IST days including today) anchored on `placed_at`; paid orders only (unpaid `pending_payment` excluded), revenue net of processed refunds, top 5 products by quantity from non-cancelled paid orders, `newContactMessages` is the all-time `status='new'` backlog. Admin order list/detail use `AdminOrderSummary`/`AdminOrderDetail` (customer contact + payments); `q` is trimmed min 2 chars substring over order number/customer name/email/phone and `from`/`to` are inclusive IST days on `placed_at` (`from > to` → `400`). `#58` optional `note` max 500 chars is stored in history and copied to `cancellationReason` on cancel; `#59` requires a 1–500 char audit `note` and updates only `orders.payment_status` + audit log (no payment/refund/status changes). `#82–#84` hide deleted accounts, return `AdminUserDetail` (`addressesCount` + latest 5 paid orders), revoke refresh sessions on block/admin demotion, and reject self-block/self-demotion/last-admin changes with `422 INVALID_STATE`; blocked login is `403 FORBIDDEN` and auth middleware re-checks the user row on every request. `#92 GET /admin/audit-logs` returns newest-first paginated audit rows filtered by `actorUserId`, `action`, `entityType`, inclusive IST `from`/`to`.
- **Public catalog:** `/site/config` and `/menu/*` need no auth. `limit` defaults to 50 on `/menu/products`; responses send `ETag` + `Cache-Control: public, max-age=60, stale-while-revalidate=300`, and a matching `If-None-Match` returns `304`. Unavailable products stay addressable with `isAvailable:false`.
- **Admin catalog & settings:** built-in dynamic category slugs (`all`, `veg`, `non-veg`, `beverages`, `desserts`) keep fixed semantics; new categories must be `curated` (custom dynamic → `400`), built-in slugs cannot be renamed/retyped, `DELETE /admin/categories/:id` soft-deactivates (`isActive=false`, `204`) preserving memberships, and `#67` curated membership is curated-only (dynamic → `422`), orders by array index, rejects duplicates/unknown/deleted IDs (`400`) and clears on empty. Product validation: pizza needs boolean `isVeg` and `shape` defaults `round`/`square` (non-pizzas reject `shape`); unique slug; name 1–120; description ≤ 2000; non-empty image URL; price ≥ 0; unique rank ≥ 1 when popular/recommended (else null); tag ≤ 40; curated-only `categoryIds`. Topping `DELETE` soft-disables (`isAvailable=false`, `204`) preserving rows/allow-lists; public endpoints omit unavailable toppings while cart lines using them become unavailable warnings; `#78` is pizza-only (`422`), dedupes IDs, rejects unknown IDs (`400`), empty = all available. `#80` keeps the fixed five core options (`small`/`medium`/`large`, `thin`/`thick`) exactly once, all active, editing only label/priceDelta/sortOrder. `#90` validates settings (IANA timezone, email, 6-digit PIN, lat/lng, fees ≥ 0, threshold nullable, minutes ≥ 1, string-map socials, `taxInclusive` must stay `true`); `#91` replaces the full week (exactly 7 days, one window/day, closed = null times, open = both `HH:MM`, `closesAt <= opensAt` wraps next day, equal invalid); both bump `catalog_version` so `/site/config` and ETags update immediately.

## Working agreement

When changing the backend:

1. Read the relevant `openapi.yaml` operations and the matching details in `plan.md`.
2. Match the contract exactly; if the contract is wrong, change it first (with a `docs/API_CHANGELOG.md` entry) and update `docs/decisions.md` when a decision changes.
3. Add handler tests at the same time as the endpoint: success, validation failure (400), auth/ownership failure (401/403), not-found (404 where applicable), and business-rule failures. Tests use real PostgreSQL and Redis; the payment provider is the built-in mock gateway (no live provider) and email delivery is mocked.
4. Keep `go test -race ./...` green in CI.
