# Decision Log

Project: **Pizzaiolo API** (`backend/`) — Go + Gin + PostgreSQL
Scope owner: backend
Related: [`plan.md`](../../plan.md) §7, [`API_CHANGELOG.md`](./API_CHANGELOG.md), [`openapi.yaml`](./openapi.yaml)

This log records every product/API decision that affects more than one module. `plan.md` §7 is the short summary; this file is the authoritative history, including alternatives considered and what a change would cost.

**Rules**

1. A decision is owned by the module that implements it and is binding on all later modules.
2. Changing a resolved decision requires: a new entry here (date, reason, impact), an update to `plan.md` §7 if the summary changes, an entry in `API_CHANGELOG.md` if the wire contract changes, and regenerated/adjusted tests.
3. Decisions are numbered `D#` to match `plan.md` §7. New decisions continue the sequence.
4. "Deferred" means intentionally out of MVP; it must not silently appear in the contract.

---

## D1 — Free delivery threshold

**Status:** Resolved · 2026-12-16
**Decision:** `free_delivery_threshold_paise = 49900` (₹499). At or above the threshold `delivery_fee_paise = 0`; below it `delivery_fee_paise = 4900` (₹49). Both values are stored in restaurant settings and exposed through `GET /api/v1/site/config`; the quote engine reads them server-side and never trusts client-supplied fees.

**Alternatives:** flat ₹49 always (breaks the footer promise); free above ₹999 (arbitrary, hurts AOV).

**Consequences:** Cart/checkout UI can show “You're ₹X away from free delivery”; the gap is `threshold - subtotal` when positive. Changing the threshold is a settings change, not a code change.

---

## D2 — Taxes

**Status:** Resolved · 2026-12-16
**Decision:** Menu prices are tax-inclusive. `tax_paise = 0` and `total_paise = subtotal_paise - discount_paise + delivery_fee_paise + tax_paise`. No GST line is rendered.

**Alternatives:** add 5% GST at checkout (would change every displayed price); separate tax config per item (over-engineering for MVP).

**Consequences:** If tax display is required later, add a `tax_paise` computation in the pricing engine and a UI line; stored order totals remain explicit, so historical orders stay correct.

---

## D3 — Payment methods

**Status:** **Superseded by D60** · 2026-12-16
**Original decision:** Two methods:
- `cod` — order is accepted immediately with `paymentStatus = pending`; an admin marks it `paid` when cash is collected.
- `online` — Razorpay order/intent created through a `PaymentGateway` interface; verification via signature check and webhook. Sandbox credentials in dev; `RAZORPAY_ENABLED=false` disables online checkout with a clean 503.

**Why it changed:** The product owner requires upfront payment only: COD is removed and MVP uses only a mock payment gateway. See D60–D64.

**Original alternatives:** Stripe (poor INR/UPI fit); manual UPI screenshot approval (no automation, fraud-prone).

**Original consequences:** Payment provider types stay out of `orders`; only `payments` rows and gateway IDs reference the provider. Refunds are admin-initiated and recorded in `refunds`.

---

## D4 — Guest checkout

**Status:** **Superseded by D28** · 2026-12-16
**Original decision:** Guests could order with name, email, phone and a delivery address snapshot; guest orders had `user_id = NULL` and were tracked by order number + email/phone.

**Why it changed:** The product owner requires login for every order (“without login you can't order”). Guest checkout, guest order tracking and nullable order ownership are removed; see D28.

---

## D5 — Cart ownership

**Status:** **Superseded by D29** · 2026-12-16
**Original decision:** Server carts existed for guests (`X-Cart-Token`) and authenticated users, with `POST /api/v1/cart/merge` on login; `localStorage` was an optimistic cache and `/pricing/quote` stayed authoritative.

**Why it changed:** With guest carts removed there is no merge source; the cart is now authenticated-only. See D29.

---

## D6 — Email provider

**Status:** Resolved · 2026-12-16
**Decision:** `Notifier` interface with three drivers selected by `EMAIL_DRIVER`:
- `log` — development default; writes rendered emails to the structured log.
- `resend` — production default when `RESEND_API_KEY` is set.
- `smtp` — fallback for self-hosted/other providers (`SMTP_*`).

Templates are embedded in the binary. Sending is best-effort and must never fail an HTTP request that already committed data; failures are logged and retried where a queue exists.

**Consequences:** Local development needs no email account. Tests assert on rendered templates, not on a provider SDK.

---

## D7 — Image hosting

**Status:** Resolved · 2026-12-16
**Decision:** Seed data keeps the existing relative paths (`/Pizza/...`, served by `client-ui/public`) and accepts absolute URLs. `imageUrl` is a plain string validated as either a rooted path or an absolute `https?` URL. Admin uploads go through `UPLOAD_DRIVER=local|s3` and return a public URL via `POST /api/v1/admin/uploads`.

> **Superseded in part by D84 (2026-12-16):** admin uploads are removed; #81 and the upload drivers/env vars do not exist in MVP. The relative-path/absolute-URL rules for `imageUrl` remain.

**Alternatives:** migrate all images to object storage now (breaks nothing but adds migration work); store blobs in Postgres (bad fit).

**Consequences:** The frontend can render the same paths it renders today. Switching to a CDN later is a data update, not a schema change. Upload validation enforces MIME type, size and extension allowlist.

---

## D8 — “Jelapeno” spelling

**Status:** Resolved · 2026-12-16
**Decision:** Display name is `Jalapeño`; slug is `jalapeno`; the legacy topping ID `2` from `topping-list.tsx` is preserved in the seed mapping so existing carts keep resolving.

**Consequences:** Frontend copy fixes itself once it reads from the API. Slug uniqueness is enforced; the legacy numeric ID is seed metadata, not a primary key.

---

## D9 — Demo order data

**Status:** Resolved · 2026-12-16
**Decision:** Catalog (categories, products, toppings, pricing options, settings) is always seeded when the table is empty. Fake historical orders are seeded only when `SEED_DEMO_DATA=true`, and the seeder refuses to run with `APP_ENV=production`.

**Consequences:** Demo screenshots still work; production never contains fabricated financial records. Demo users/orders are marked with a seed tag for safe cleanup.

---

## D10 — Social login

**Status:** Resolved (deferred) · 2026-12-16
**Decision:** Email/password + refresh-cookie auth is MVP. Google/Apple/Facebook buttons stay “coming soon”. The route `POST /api/v1/auth/oauth/{provider}` is documented in the contract but always returns `501` until the optional M12 task (#16) is implemented.

**Consequences:** `users` table has no provider columns yet; adding OAuth later means a `user_identities` table and real handlers behind the existing route, which is backward compatible. Clients must treat `501` as “hide the social buttons”.

---

## D11 — Coupons / promo codes

**Status:** Resolved (deferred) · 2026-12-16
**Decision:** `couponCode` and `discount_paise` are reserved in quote/order payloads and always `null`/`0` in MVP. No coupon validation, no admin coupon UI or endpoints.

**Consequences:** Adding coupons later is additive: a `coupons` table plus validation inside the pricing engine. Clients already understand the discount field.

---

## D12 — Opening hours enforcement

**Status:** Resolved · 2026-12-16
**Decision:** `is_accepting_orders` is always enforced for new orders (503 `SERVICE_UNAVAILABLE` with a friendly message). Opening-hours-derived open/closed state is computed and exposed in site config, but only blocks orders when `SCHEDULE_ENFORCEMENT=true` (default `false`).

**Consequences:** Operators have a single manual kill switch that always works; schedule enforcement is opt-in once hours are verified. Quote responses expose `isAcceptingOrders` and the next opening time.

---

## D13 — Admin UI

**Status:** Resolved · 2026-12-16
**Decision:** This project delivers the admin **API only**, documented in Swagger/Redoc. A separate admin UI is out of scope. All admin routes require `role=admin` and are grouped under `/api/v1/admin/*`.

**Consequences:** Admin flows must be fully usable via documented API calls; every admin mutation has request/response schemas and appears in the changelog.

---

## D14 — Go module path

**Status:** Resolved · 2026-12-16
**Decision:** Module path `github.com/LoganX64/NextJS-Pizza/backend`, Go 1.25 toolchain.
**Alternatives:** `pizzaiolo/backend` (local-only, breaks `go get` and forks).
**Consequences:** All imports use the full path; the backend stays a submodule of the monorepo, built from `backend/`.

---

## D15 — Task runner

**Status:** Resolved · 2026-12-16
**Decision:** No Makefile/Taskfile. Document plain commands: `go build -o bin/api ./cmd/api`, `go test -race ./...`, `go run ./cmd/migrate up`, `go run ./cmd/seed`, `sqlc generate`.
**Alternatives:** GNU make on Windows (extra install); Taskfile (extra tool); PowerShell wrappers (duplicate command definitions).
**Consequences:** One source of truth for commands in `backend/README.md`; CI runs the same commands. The earlier plan gate `make build` is replaced by `go build`.

---

## D16 — Query layer

**Status:** Resolved · 2026-12-16
**Decision:** Use `sqlc` for all database access. SQL lives in `backend/queries`, config in `backend/sqlc.yaml`, generated code is committed in `backend/db/sqlc`.
**Alternatives:** Hand-written `pgx` repositories (more boilerplate and runtime scan errors); hybrid.
**Consequences:** Regenerating requires `sqlc generate` after schema/query changes; CI checks the generated code is current. No hand-written row scanning.

---

## D17 — Development and test database

**Status:** Resolved · 2026-12-16
**Decision:** Use the locally installed PostgreSQL 16 with two databases: `pizzaiolo` (dev) and `pizzaiolo_test` (tests). CI uses a `postgres:16` service container. Tests refuse to run against any database whose name does not end in `_test`.
**Alternatives:** Testcontainers (slower, Docker dependency); shared compose Postgres (still needs local Docker).
**Consequences:** Fast local tests; CI is isolated from the developer machine. `.env.example` includes `TEST_DATABASE_URL`.

---

## D18 — Migration policy

**Status:** Resolved · 2026-12-16
**Decision:** `golang-migrate` with SQL files embedded in the binary. `cmd/migrate up|down|version` is the explicit interface. The API auto-applies migrations at startup only when `APP_ENV=development` and `AUTO_MIGRATE=true`; production deploys run `cmd/migrate up` explicitly.
**Alternatives:** Always auto-apply (races between instances); always manual locally (slower feedback).
**Consequences:** Single migration implementation; `schema_migrations` tracks versions; readiness reports the current version.

---

## D19 — Primary keys: UUID v7

**Status:** Resolved · 2026-12-16
**Decision:** All primary keys are UUID v7 generated in Go with `github.com/google/uuid` before insert. Tables declare `id UUID PRIMARY KEY` with no default. Seed data uses generated IDs.
**Alternatives:** UUID v4 with `gen_random_uuid()` (simpler, random index inserts); bigint sequences (leaks volume, harder to expose).
**Consequences:** Every insert must supply an ID; SQL seed scripts cannot rely on a DB default. IDs sort by creation time and reveal approximate creation time. `pgcrypto` is not required.

---

## D20 — Rate limiting with Redis

**Status:** Resolved · 2026-12-16
**Decision:** Redis 7 backs rate limiting. Dev uses `docker-compose` Redis; CI uses a `redis:7` service container. Middleware is **fail-open**: if Redis is unreachable, requests proceed, an error is logged, and metrics should surface it. Limits: auth 10/min, contact 5/min, general 120/min (env-configurable). Redis client and middleware land in M1; per-route limits are applied as endpoints are implemented (M3+).
**Alternatives:** In-memory counters (per-instance only); fail-closed (an outage would take down ordering).
**Consequences:** `REDIS_URL` is required config; Redis is not part of `/readyz` (a Redis outage degrades protection, not availability). Tests flush a dedicated Redis DB.

---

## D21 — CI and per-endpoint tests

**Status:** Resolved · 2026-12-16
**Decision:** Add `.github/workflows/backend-ci.yml` in M1, triggered on push to `main` and on pull requests. It runs `go vet`, `go test -race ./...` and `go build` with `postgres:16` + `redis:7` services. Every endpoint task is done only when integration tests cover success, validation failure (400), auth/ownership failure (401/403), not-found (404 where applicable) and business-rule failures. Tests never call a live payment provider: MVP uses the built-in `mock` gateway, and email delivery is mocked.
**Alternatives:** CI at M12 (late regressions); unit tests only (misses routing/auth/DB issues).
**Consequences:** Each module grows its test suite; M12's authorization matrix reuses these tests rather than duplicating them.

---

## D22 — Seed data source

**Status:** Resolved · 2026-12-16
**Decision:** The seed catalog is a committed snapshot at `backend/seeds/catalog.json`, exported from the currently deployed `client-ui/src/data/menu.ts` with `backend/scripts/export-menu.mjs` (Node 22 type stripping). It contains every item the owner sells today: 16 pizzas and 6 beverages, with names, descriptions, prices and image paths unchanged. `cmd/seed` reads the JSON; after M12 the API is the source of truth and `menu.ts` is deleted.
**Alternatives:** Hand-written Go literals (drift risk, noisy diffs); SQL seed files (harder to regenerate from TS).
**Consequences:** Re-export and review the JSON whenever the frontend menu changes before M12. Seed must never invent products; parity tests assert 22 products and `price × 100`.

---

## D23 — Money columns are BIGINT

**Status:** Resolved · 2026-12-16
**Decision:** Every `*_paise` column is `BIGINT`. No floating point is used anywhere.
**Alternatives:** `INT` (max ₹2.14 crore per value; sufficient but inconsistent with §2).
**Consequences:** Go uses `int64` for money; JSON stays a number. Aggregations are safe and no casts are needed.

---

## D24 — Opening hours seed

**Status:** Resolved · 2026-12-16
**Decision:** Use the footer's detailed schedule:
- Monday–Thursday: 11:00–23:00
- Friday–Saturday: 11:00–00:00 (midnight)
- Sunday: 12:00–22:00

`closes_at = 00:00` is interpreted as “closes the next day” (`close <= open`). The contact page's “Mon–Sun 11:00–23:00” text is stale and is corrected in M12.
**Alternatives:** Contact-page schedule (simpler but contradicts the footer); ask the owner for new hours.
**Consequences:** Opening-hours logic must handle next-day closing; `/site/config` returns per-day rows.

---

## D25 — Default topping availability

**Status:** Resolved · 2026-12-16
**Decision:** Seed no `product_toppings` rows. The pricing/catalog rule is: no rows for a pizza means **all available toppings are allowed**. Admin can later create a restrictive allow-list per product.
**Alternatives:** Seed all 16 × 3 combinations (48 redundant rows); hard-code the current 3 toppings (blocks admin changes).
**Consequences:** Product detail returns all available toppings today; adding a row to `product_toppings` flips that product to explicit allow-list mode.

---

## D26 — Demo order contents

**Status:** Resolved · 2026-12-16
**Decision:** Demo orders use only real seeded products. The `orders.ts` items “Garlic Bread” and “Coke” are skipped because they are not in the catalog. Demo orders are only created when `SEED_DEMO_DATA=true` and never in production.
**Alternatives:** Add Garlic Bread/Coke to the catalog (invents products the owner may not sell); skip demo orders entirely.
**Consequences:** The order-history UI still has realistic data; catalog parity remains exact.

---

## D27 — Admin seeding

**Status:** Resolved · 2026-12-16
**Decision:** `cmd/seed` creates an admin from `ADMIN_EMAIL`/`ADMIN_PASSWORD` only when that email does not exist. If it exists, role and password are left unchanged and a warning is logged. Seeding is idempotent.
**Alternatives:** Reset/promote every run (dev convenience, production risk); abort with an error (blocks deploys).
**Consequences:** Manual password changes survive re-seeding. A forgotten dev password must be reset via PostgreSQL/API, not by re-running seed.

---

## D28 — Ordering requires an authenticated account

**Status:** Resolved · 2026-12-16 (supersedes D4)
**Decision:** Every order belongs to an authenticated customer. Checkout (`POST /orders`), order history, active order, detail, tracking, cancellation and reorder all require `bearerAuth` and enforce ownership. Guest checkout, `orders.user_id = NULL`, `guest_name`/`guest_email`/`guest_phone`, `guestAccessToken` and public `GET /orders/track` (#48) are removed. Menu, quotes and site config stay public. Demo orders are attached to a seeded demo customer because `orders.user_id` is `NOT NULL`.
**Alternatives:** guest checkout (product owner rejected it); optional login only at payment.
**Consequences:** The OpenAPI contract drops from 91 to 89 operations (88 after D36 retires avatar upload); order authorization is uniform (“owner or admin”), which makes the M12 authorization matrix simpler. The frontend must gate cart writes and checkout behind login.

---

## D29 — Cart is authenticated-only

**Status:** Resolved · 2026-12-16 (supersedes D5)
**Decision:** `carts.user_id` is `NOT NULL UNIQUE`; one cart per user. `guest_token_hash`, `expires_at`, the `cartToken` security scheme, the `X-Cart-Token` header and `POST /cart/merge` (#41) are removed. `localStorage` remains an optimistic client cache for instant UI only; the server re-prices every line on read and at checkout.
**Alternatives:** keep guest carts and merge on login (rejected with D28); keep localStorage-only cart (loses cross-device state and server validation).
**Consequences:** No cart cleanup job for guests; the frontend shows a login gate before any cart mutation. `PRICE_CHANGED`/`PRODUCT_UNAVAILABLE` remain part of checkout.

---

## D30 — Email verification via 6-digit OTP

**Status:** Resolved · 2026-12-16
**Decision:** Verification is an email OTP, only while the email is unverified:
- `POST /auth/register` creates an unverified user, sends a 6-digit code and returns `201 {user, verificationRequired: true}` with **no session**.
- `POST /auth/login` with a correct password but unverified email returns `403 EMAIL_NOT_VERIFIED`, sends/refreshes the code (rate-limited) and sets no cookie.
- `POST /auth/verify-email {email, code}` marks `email_verified_at`, consumes the code and returns a session (`AuthResponse` + refresh cookie).
- `POST /auth/resend-verification {email}` is public, always `202`, 60-second cooldown, 5/hour/email.
- Code rules: 6 digits, 10-minute expiry, SHA-256 hash at rest, max 5 attempts, a new code invalidates older unconsumed codes.
- After verification, login is email + password only; no OTP on later logins.

**Alternatives:** verification link (24 h) — replaced because the product owner asked for OTP; OTP on every login — explicitly rejected.
**Consequences:** Registration no longer signs the user in; the frontend needs a verification screen. `auth_action_tokens` now only issues password-reset links. `email_otp_codes` is a new table (M2 migration/T2.1).

---

## D31 — Mobile number and future SMS verification

**Status:** Resolved · 2026-12-16
**Decision:** `users.phone` remains optional at registration. `users.phone_verified_at TIMESTAMPTZ NULL` is added now and stays `NULL`; SMS OTP, phone verification and phone-based recovery are deferred to a later module.
**Alternatives:** require phone at registration now (cannot be verified yet); defer the column too (extra migration later).
**Consequences:** Email OTP is the only MVP verification. The schema and API can add SMS without renaming fields; no endpoint exposes `phoneVerified` yet.

---

## D32 — Password hashing with Argon2id

**Status:** Resolved · 2026-12-16
**Decision:** Argon2id only: 19 MiB memory, 2 iterations, 1 thread, 16-byte random salt, PHC-encoded string (`$argon2id$v=19$m=19456,t=2,p=1$...`). bcrypt is not used.
**Alternatives:** bcrypt cost 12 (simpler, weaker against GPU cracking).
**Consequences:** Hashing runs in `internal/auth`; tests verify the PHC format and constant-time comparison. CPU/memory cost is bounded and documented for CI.

---

## D33 — Session lifetime and refresh-token delivery

**Status:** Resolved · 2026-12-16
**Decision:** Access JWT 15 minutes (HS256; `sub`, `role`, `iat`, `exp`, `jti`). Refresh tokens are 256-bit random, stored as SHA-256 hashes, rotated on every refresh with family reuse detection. Expiry is **absolute**: 30 days when `rememberMe=true`, 7 days otherwise; rotation never extends it. Browsers receive the token only in an `HttpOnly` cookie (path `/api/v1/auth`, `Secure` in production, `SameSite=Lax` locally and `None` in cross-site production). JSON `refreshToken` is returned only when the request carries `X-Client-Type: native`.
**Alternatives:** sliding expiry (never logs active users out, but unbounded stolen-token life); returning tokens in JSON to browsers (XSS risk).
**Consequences:** Monthly re-login for “remember me” users. Logout revokes the family and clears the cookie. Cookie attributes are covered by integration tests.

---

## D34 — Abuse protection: rate limits only

**Status:** Resolved · 2026-12-16
**Decision:** No account lockout. Redis limits: login 10/min/IP + 5/min/email, register 5/hour/IP, forgot-password 3/hour/email, verify-email 10/min/IP, resend-verification 5/hour/email, plus the 5-attempt cap per OTP and a 60-second resend cooldown. Limiter stays fail-open (D20).
**Alternatives:** 15-minute lockout after 5 failures (attackers can lock out victims); both.
**Consequences:** Brute force is slowed but not impossible; passwords must meet policy and OTP attempts are capped. Security-relevant denials are logged with request IDs.

---

## D35 — Password reset links

**Status:** Resolved · 2026-12-16
**Decision:** `POST /auth/forgot-password` always returns `202` and, when the account exists, creates a single-use `auth_action_tokens` row with a **1-hour** expiry and emails `${SITE_URL}/reset-password?token=…`. `POST /auth/reset-password {token, newPassword}` validates and consumes the token and revokes **all** refresh-token families.
**Alternatives:** 24-hour link (the M3 answer 4a assumed link-based verification; that value now applies nowhere); shorter 15-minute window (more support burden).
**Consequences:** The frontend needs a reset page; the token is never logged. Verification links are not used at all (D30).

---

## D36 — Preset avatars, no user image uploads

**Status:** Resolved · 2026-12-16
**Decision:** Users never upload images. `users.avatar_key TEXT NOT NULL DEFAULT 'neutral-default'` stores a key from the configured `AVATAR_KEYS` allowlist (default `neutral-default,male-default,female-default`). The image files live in `client-ui/public/avatars/` and are supplied by the site owner. `PATCH /users/me` validates the key; unknown keys return `400`. `POST /users/me/avatar` (#19), `AvatarResponse` and `avatarUrl` are removed. Admin menu-image upload (#81, M11) is unaffected because it is a different feature.

> **Superseded in part by D84 (2026-12-16):** admin image upload #81 is retired; no admin uploads exist either.
**Alternatives:** user uploads in M4 with local/S3 storage (rejected: owner supplies the avatar art); defer uploads to M11 (still requires a user-upload endpoint later).
**Consequences:** Contract drops from 89 to 88 operations. The API stores only a short string; no upload middleware, storage driver or public `/uploads/avatars` route is needed for profiles. `AVATAR_KEYS` is validated at startup.

---

## D37 — Optional gender chooses the initial avatar

**Status:** Resolved · 2026-12-16
**Decision:** `users.gender TEXT NULL CHECK (gender IN ('male','female','other'))` is optional and collected at registration or in `PATCH /users/me`. When `avatarKey` is omitted, the server picks `male-default`, `female-default` or `neutral-default` from `gender`; with no gender it uses `neutral-default`. Changing gender later does **not** overwrite an avatar the user already has. Responses include `gender` and `avatarKey`.
**Alternatives:** require gender (unnecessary friction); no gender column at all (everyone starts neutral).
**Consequences:** The profile contract gains `gender` and `avatarKey`; the UI can group the preset picker by gender. No extra endpoint is needed.

---

## D38 — Maximum 5 saved addresses

**Status:** Resolved · 2026-12-16
**Decision:** A user may have at most **5 active** (`deleted_at IS NULL`) addresses. The cap is enforced in the address service inside a transaction with the insert/restore; the 6th create returns `409 CONFLICT`.
**Alternatives:** 10 (more UI surface than needed); unlimited (abuse and clutter).
**Consequences:** Tests cover the 5th succeeding and the 6th failing, including under concurrency. Soft-deleted rows do not count toward the cap, so deleting an address frees a slot.

---

## D39 — Address validation

**Status:** Resolved · 2026-12-16
**Decision:** `state` is required (`TEXT NOT NULL`, no default) and `postal_code` must match `^[0-9]{6}$`. Phones are normalized to E.164 with a `+91` default (accept `9800098998`, `+919800098998`, `09800098998`, store `+919800098998`). `recipientName`, `line1`, `city` and `country` are required; `country` defaults to `IN`.
**Alternatives:** default state to Delhi (wrong for most customers); free-text PIN (breaks delivery routing later).
**Consequences:** Checkout and address CRUD reject malformed PINs with `400`; stored snapshots are always 6-digit PINs. The M2 migration adds the CHECK constraint.

---

## D40 — Email is immutable in MVP

**Status:** Resolved · 2026-12-16
**Decision:** Email is the login identifier and cannot be changed through the API. `PATCH /users/me` rejects `email` and unknown fields with `400`. Changing an email later would require verifying the new address with an OTP before switching.
**Alternatives:** allow change now with password + OTP to the new address (adds an endpoint, OTP reuse and migration work in M4).
**Consequences:** Support cannot rename an account's email; users who need a different email must register a new account (allowed, because deletion frees the old address — D41).

---

## D41 — Account deletion anonymizes the email

**Status:** Resolved · 2026-12-16
**Decision:** `DELETE /users/me {password}` soft-deletes the account: revoke every refresh-token family, set `deleted_at`, rewrite `email` to `deleted+<uuid>@invalid.local`, set `full_name` to “Deleted user”, clear `phone`, `gender` and `avatar_key`, and keep orders (and their snapshots) for financial records. The original email is released immediately and can be registered again.
**Alternatives:** reserve the email forever (permanent support burden); 30-day cooldown (extra job/query, feels like a bug to customers).
**Consequences:** Two user rows can represent the same person; radio/tax reports still resolve through `orders.user_id`. Login and refresh fail for deleted rows. Re-registration runs the normal email-OTP flow.

---

## D42 — Public menu page size

**Status:** Resolved · 2026-12-16
**Decision:** `GET /menu/products` defaults to `limit=50` (max 100), so the 22-item seed menu is returned in one request. All other paginated endpoints keep the shared default of 20. `meta` still reports `page`, `limit`, `total`, `totalPages`.
**Alternatives:** shared default 20 (forces the frontend to page two items today); no pagination (breaks as the catalog grows).
**Consequences:** The Home menu can render every product from one call while the contract stays pagination-ready. A dedicated `ProductLimitParam` keeps admin defaults unchanged.

---

## D43 — Unavailable products stay addressable

**Status:** Resolved · 2026-12-16
**Decision:** A product that exists but has `is_available = false` still returns `200` from `GET /menu/products/:slug` with `isAvailable:false`. `404` is returned only for unknown, soft-deleted or unpublished slugs. The list hides unavailable items by default (`availableOnly=true`) but accepts `availableOnly=false` so a client can render a “sold out” overlay.
**Alternatives:** `404` for unavailable (loses the difference between sold out and deleted); always show unavailable in lists (clutters the menu).
**Consequences:** Cart lines and bookmarks can explain a sold-out item instead of looking broken. Checkout and pricing still reject unavailable products with `PRODUCT_UNAVAILABLE`.

---

## D44 — Menu search semantics

**Status:** Resolved · 2026-12-16
**Decision:** `q` is trimmed, must be at least 2 characters, and is matched case-insensitively as a substring of product **name or description** using a `pg_trgm` GIN index. Shorter queries return `400 VALIDATION_ERROR`. Results respect category, diet, availability and sort parameters.
**Alternatives:** name-only search (misses “paneer” in descriptions); Postgres full-text search (stemming/ranking complexity not needed for 22 items).
**Consequences:** Search behaves like the existing client-side filter. The trigram index is created in the M2 catalog migration.

---

## D45 — Recommendation ordering

**Status:** Resolved · 2026-12-16
**Decision:** `GET /menu/recommendations` returns products in this order: popular (`is_popular`, then `popular_rank`), then the same `category_type` by `sort_order`; excluded IDs/slugs and unavailable products are skipped. The result is deterministic for the same input, limited to 6 by default and capped at 12. Ties break by name, then id.
**Alternatives:** random selection (the strip reshuffles while the user reads it); category-only by `sort_order` (recommends weak sellers).
**Consequences:** The cart “You Might Also Like” strip is stable and testable; repeated calls return identical ordering.

---

## D46 — Catalog caching and ETags

**Status:** Resolved · 2026-12-16
**Decision:** `GET /site/config` and all public `/menu/*` GETs return `ETag` and `Cache-Control: public, max-age=60, stale-while-revalidate=300`; a matching `If-None-Match` returns `304` with no body. The ETag is derived from `restaurants.catalog_version`, which every admin catalog/settings write increments in the same transaction.
**Alternatives:** `max-age=300` (a sold-out item can look available for five minutes); `no-store` (every page view hits PostgreSQL).
**Consequences:** At most ~60 seconds of visible staleness; checkout always re-prices so money is never wrong. Admin changes invalidate naturally without manual purges.

---

## D47 — Open/closed state in site config

**Status:** Resolved · 2026-12-16
**Decision:** `SiteConfig` exposes `restaurant.timezone` (IANA, default `Asia/Kolkata`) and `isOpenNow`, computed from `opening_hours` in that timezone (including next-day closing). `isOpenNow` is informational only; accepting orders is controlled solely by `isAcceptingOrders` (D12). Admin settings can read and update `timezone`.
**Alternatives:** client derives open/closed (clock/timezone bugs in the browser); omit the field (footer cannot say “Closed now”).
**Consequences:** The server owns timezone math and can be tested at boundaries. Schedule-based order blocking remains opt-in, so a misconfigured schedule cannot stop sales.

---

## D48 — Pizza size and crust are required

**Status:** Resolved · 2026-12-16
**Decision:** Every pizza line in a quote, cart write or checkout must include both `size` and `crust`; missing values return `400 VALIDATION_ERROR`. Beverages, sides and desserts must omit both (sending either returns `400`). Valid option slugs are resolved server-side and priced from `sizes`/`crusts`.
**Alternatives:** default to medium + thin when omitted (hides pricing mistakes); make crust optional (undefined price).
**Consequences:** The customize dialog already forces both fields, so no frontend change is needed. Tests cover missing, unknown and forbidden options.

---

## D49 — Unavailable cart lines are retained

**Status:** Resolved · 2026-12-16
**Decision:** When a product, topping or required option becomes unavailable, `GET /cart` keeps the line in `items` with `isAvailable:false` and `unavailableReason`, excludes it from `subtotalPaise`/`totalPaise`, and adds a `warnings` entry. `POST /orders` rejects the cart with `409 PRODUCT_UNAVAILABLE` until the customer removes or replaces the line. The server never auto-deletes cart lines.
**Alternatives:** auto-remove silently (surprising data loss); return `409` from `GET /cart` (blocks the whole page).
**Consequences:** The cart UI needs a warning state per line. Totals remain honest and checkout cannot proceed with an unpriced item.

---

## D50 — Cart limits

**Status:** Resolved · 2026-12-16
**Decision:** A cart holds at most **50 distinct lines** (the 51st add returns `409 CONFLICT`), each line has quantity **1–20**, and a pizza may have at most **10 toppings**. Duplicate topping IDs are deduplicated before `customization_key` is computed, so `[cheese, cheese]` and `[cheese]` merge into one line.
**Alternatives:** 20 lines / 5 toppings (too tight for a family order); no cap (abuse and huge payloads).
**Consequences:** Limits live in the service layer and are covered by concurrency tests. Quantity updates cap at 20.

---

## D51 — No expected-total price guard

**Status:** Resolved · 2026-12-16
**Decision:** Quotes and carts do not accept a client-supplied expected total. The server returns authoritative totals and the client may diff them for display. `PRICE_CHANGED` stays documented but is not raised in MVP; checkout always uses current prices.
**Alternatives:** optional `expectedTotalPaise` → `409 PRICE_CHANGED` (adds a confirmation flow); required echo at checkout (breaks the simple flow).
**Consequences:** One pricing path; no stale client value can block an order. Price changes between cart and checkout are reflected, not rejected.

---

## D52 — Minimum order is shown, not enforced by quote

**Status:** Resolved · 2026-12-16
**Decision:** `POST /pricing/quote` and `GET /cart` always succeed and return `minOrderPaise` plus `amountToMinOrderPaise` (0 when met). `POST /orders` enforces the minimum and returns `422 MIN_ORDER_NOT_MET` below it. The new error code is part of the error envelope.
**Alternatives:** quote returns `422` below the minimum (the cart page becomes an error page); no minimum in MVP (loses configurable behaviour).
**Consequences:** The cart can show “Add ₹X more for delivery”. Seeds may keep `min_order_paise = 0`, in which case the shortfall is always 0.

---

## D53 — Order numbers use the restaurant timezone date

**Status:** Resolved · 2026-12-16
**Decision:** `PZYYYYMMDD-NNN` uses the calendar date in the restaurant timezone (`restaurants.timezone`, default `Asia/Kolkata`). The `order_number_counters.day` key is that local date, so the daily sequence resets at local midnight.
**Alternatives:** use UTC (at 00:30 IST the order number shows yesterday's date); drop the date from the number.
**Consequences:** Receipts match the customer's local date. Tests exercise the IST/UTC boundary (e.g. 00:30 IST).

---

## D54 — Cancellation is allowed only before preparation starts

**Status:** Resolved · 2026-12-16
**Decision:** Customers can cancel in `pending_payment`, `placed` and `confirmed`. Once the order reaches `preparing` (or later `out_for_delivery`, `delivered`) or is already `cancelled`, `POST /orders/{idOrNumber}/cancel` returns `422 INVALID_STATE`. The state machine no longer allows `preparing → cancelled`; `cancelled` remains reachable from `pending_payment`, `placed` and `confirmed`.
**Alternatives:** cancel only in `pending_payment`/`placed` (too restrictive for prepaid orders awaiting confirmation); also allow cancelling during `preparing`.
**Consequences:** Kitchen work is not cancelled after preparation starts. Status transitions and tests enforce the matrix.

---

## D55 — Cancellation reason is optional free text

**Status:** Resolved · 2026-12-16
**Decision:** The cancel request body is optional; `reason` is optional free text, trimmed, max 500 characters. Omitted or empty becomes `null` in `orders.cancellation_reason`; longer values return `400 VALIDATION_ERROR`. A provided reason is stored and shown in admin order detail/history.
**Alternatives:** required reason (adds friction to cancelling); fixed dropdown list (needs maintenance and an “Other” field anyway).
**Consequences:** No reason is required to cancel. Free-text data is available for support/analytics when supplied.

---

## D56 — Reorder partially rebuilds from any order

**Status:** Resolved · 2026-12-16
**Decision:** `POST /orders/{idOrNumber}/reorder` works for any order owned by the caller regardless of status. It rebuilds cart lines from the order's product references using current prices, options and availability, skips unavailable/deleted items, returns `200` with the cart (including `warnings` for skipped items), and returns `409` only when no line from the order can be added. Quantity is capped at 20 and cart line limits apply.
**Alternatives:** delivered orders only (blocks reordering an active favourite); all-or-nothing failure (one sold-out side blocks the whole order).
**Consequences:** Reordering is useful even when part of the old order is unavailable; warnings tell the customer what was skipped. Another user's order still returns `404`.

---

## D57 — Checkout Idempotency-Key is optional with a 24-hour replay window

**Status:** Resolved · 2026-12-16
**Decision:** `Idempotency-Key` remains optional on `POST /orders`. When supplied, a replay by the same customer within 24 hours returns the same order instead of creating a duplicate. Keys are scoped per user; keys older than 24 hours are cleared so they can be reused. Without a key, each successful call creates a new order.
**Alternatives:** required key (forces every client to generate one); required only for online payments (inconsistent retry behaviour); permanent key storage (blocks legitimate reuse).
**Consequences:** Retries are safe when clients send a key, while simple clients keep working. Integration tests cover replay and no-key distinct orders.

---

## D58 — ETA is computed once at placement and never recalculated

**Status:** Resolved · 2026-12-16
**Decision:** `estimated_delivery_at = placed_at + estimated_delivery_minutes` is computed once when the order is placed and stored on the order. It is never recalculated on later status changes or for tracking responses. All orders are prepaid: placement is when mock payment capture transitions the order from `pending_payment` to `placed` (D61).
**Alternatives:** recalculate on status changes (the promised time moves); set manually per order by admins.
**Consequences:** Tracking shows a stable delivery estimate. Tests assert the stored value is unchanged after status transitions.

---

## D59 — Delivery is limited to Delhi

**Status:** Resolved · 2026-12-16
**Decision:** The restaurant only delivers within Delhi. An address is serviceable when `state` is `Delhi` or `New Delhi` (case-insensitive) and `postalCode` starts with `110`. Address create/update rejects non-Delhi addresses with `422 DELIVERY_AREA_NOT_SERVICEABLE`, and checkout re-validates the saved or inline delivery address with the same rule. Quote remains accessible with its optional partial address; serviceability is enforced when saving an address and at checkout.
**Alternatives:** state only (accepts fake/odd combinations); PIN prefix only (accepts mislabelled states); checkout-only (lets users save unusable addresses).
**Consequences:** Non-Delhi addresses cannot be saved or used for orders. The seeded address (`New Delhi`, `110001`) is valid. Tests cover valid Delhi combinations and rejected state/PIN mismatches on address writes and checkout.

---

## D60 — Mock-only upfront payment; COD removed

**Status:** Resolved · 2026-12-16 (supersedes D3)
**Decision:** Every order is paid upfront through the `PaymentGateway` interface, but MVP implements only the `mock` provider; no COD path exists. `paymentMethod` is `online` only. Real gateways (e.g. Razorpay) are deferred and will implement the same interface and provider-generic webhook route. Config uses `PAYMENT_PROVIDER=mock`, `MOCK_PUBLIC_KEY_ID` and `MOCK_WEBHOOK_SECRET` (the `RAZORPAY_*` variables are removed).
**Alternatives:** keep COD alongside online payment (rejected: product owner requires all orders to be prepaid); integrate a real gateway now (deferred: mock flow is enough for MVP and deterministic tests).
**Consequences:** Checkout always creates a `pending_payment` order awaiting mock payment capture; `orders.payment_method` is always `online`, and `payments.provider` is always `mock`. No COD-specific admin marking exists.

---

## D61 — Payment flow and paid-only order visibility

**Status:** Resolved · 2026-12-16
**Decision:** Keep the existing endpoint flow:
- #42 checkout creates a `pending_payment` order (`payment_status='pending'`, `placed_at` and `estimated_delivery_at` null) and a `payments` row (`provider=mock`, `status=created`).
- #50 creates a mock intent (`provider=mock`, provider order ID, placeholder `publicKeyId`, amount, currency). It is blocked once the order is paid, cancelled or refunded (`422 INVALID_STATE`); without `Idempotency-Key` each call creates a new attempt, while a supplied key replays the same intent for 24 hours. `pending_payment` orders do not expire automatically.
- #51 mock verification succeeds when `providerOrderId` belongs to the order's payment and `providerPaymentId` is a non-empty string (`signature` is ignored by mock). It marks the payment `captured`, moves the order to `placed`, sets `placed_at` and the fixed `estimated_delivery_at`, and writes history; replays are idempotent. #52 signed mock webhook processes `payment.captured`, `payment.failed` and `refund.processed` atomically and idempotently.
- Only paid orders (`placed` and later) are visible/actionable to the restaurant/admin. Unpaid `pending_payment` orders are customer-only: excluded from admin lists/search/dashboard/stats and `404` on admin detail. A failed payment keeps the order `pending_payment` and allows another attempt.
**Alternatives:** auto-expire unpaid orders (extra cleanup job, deferred); create the order only after payment succeeds (needs a pre-order payment session); show unpaid orders to admins (rejected: kitchen should only see paid orders).
**Consequences:** Customers can retry a failed or abandoned payment from their order. Admin order views must filter to paid orders. Notifications for order placement fire only when payment is captured, not at `pending_payment` checkout.

---

## D62 — Cancellation and automatic full refunds before preparation

**Status:** Resolved · 2026-12-16
**Decision:** Customer cancellation remains allowed in `pending_payment`, `placed` and `confirmed`; once the order reaches `preparing`, `out_for_delivery` or `delivered`, cancellation is refused with `422 INVALID_STATE` and no refund is issued. Cancelling `pending_payment` cancels the unpaid order with no refund. Cancelling a paid order in `placed` or `confirmed` — by the customer via #47 or by an admin via #58 — immediately issues a full refund under the mock provider (payment/order `payment_status` becomes `refunded`). Real gateways later add a confirmation step before a refund is marked processed.
**Alternatives:** require an admin to refund separately after cancellation (rejected: leaves paid cancelled orders); allow refunds during preparation (rejected: product rule — no refund once prepared or out for delivery).
**Consequences:** Both customer and admin cancellations are audited with a processed refund row when payment was captured. Tests cover paid cancellation in `placed`/`confirmed`, unpaid cancellation in `pending_payment`, and blocked cancellation/refund at `preparing` and later.

---

## D63 — Admin refunds and payment-status correction

**Status:** Resolved · 2026-12-16
**Decision:** Admin refund endpoint #60 is allowed only while the order is `placed` or `confirmed`. Under the mock provider the refund is processed immediately (`status='processed'`, `processed_at` set, mock provider refund ID recorded). Omitted `amountPaise` refunds the full remaining captured amount; partial refunds must be positive and no greater than the remaining captured amount. Over-refunding or requesting a refund once the order is `preparing`, `out_for_delivery` or `delivered` returns `422`. Payment and order `payment_status` become `partially_refunded` or `refunded` accordingly. #59 remains manual payment-status correction for reconciliation with an audit note; it never creates a refund, and COD does not exist.
**Alternatives:** manual-only refund bookkeeping (rejected: not auditable or automatic); allow partial refunds after preparation (rejected: same product rule as D62).
**Consequences:** Refund totals are computed against captured minus already-refunded amounts. Tests cover full refund, partial followed by remaining, over-refund, after-preparation rejection, and #59 recording an audit note without a refund.

---

## D64 — Provider contract details for the mock gateway

**Status:** Resolved · 2026-12-16
**Decision:** Wire contract details:
- `paymentMethod` enum is `[online]` on `OrderRequest` and `Order`; `cod` is removed.
- `provider` enums are `[mock]` for the webhook path parameter (`ProviderParam`), `CreatePaymentRequest.provider`, `Payment.provider`, `PaymentIntent.provider`, and the admin payments `provider` filter.
- Webhook route is `POST /api/v1/payments/webhook/{provider}` with `provider=mock`; the signature header is `X-Webhook-Signature`, verified as HMAC-SHA256 over the raw request body using `MOCK_WEBHOOK_SECRET`.
- #51 mock verification accepts a matching `providerOrderId` for the order's payment plus a non-empty `providerPaymentId` and ignores the `signature` value. Real gateways will enforce HMAC signature verification later.
- `PaymentIntent.publicKeyId` is a mock placeholder (`MOCK_PUBLIC_KEY_ID`, default `mock_public_key`). Mock IDs use prefixes (`mock_order_<uuid>`, `mock_pay_<uuid>`, `mock_refund_<uuid>`).
**Alternatives:** hardcode a real provider enum (blocks future providers and misrepresents MVP); verify a fake signature in mock (adds test-only complexity without product value).
**Consequences:** The wire contract stays provider-generic. Adding a real provider later only needs a new provider implementation and enum extension.

---

## D65 — Contact subject whitelist

**Status:** Resolved · 2026-12-16
**Decision:** `POST /contact` accepts only the five form subjects: `General enquiry`, `Order support`, `Catering & events`, `Feedback`, `Partnership`. The value is trimmed and matched case-insensitively against that whitelist; the canonical label is stored in `contact_messages.subject`. Any other subject returns `400 VALIDATION_ERROR`.
**Alternatives:** accept any non-empty subject (allows spam/garbage categories); map unknown subjects to `General enquiry` (silently loses sender intent).
**Consequences:** The DB CHECK constraint allows only the canonical labels, and the contract documents the whitelist. Adding a future subject requires updating the whitelist, constraint and tests.

---

## D66 — Contact acknowledgement and admin reply emails

**Status:** Resolved · 2026-12-16
**Decision:** Every accepted contact submission enqueues an acknowledgement email to the submitted address. Admin reply (#88) emails the customer with the admin's reply text. Both are best-effort async after commit: delivery failures are logged and never fail the HTTP request, and #88 still records the reply and sets `status='replied'`.
**Alternatives:** no contact emails (sender gets no feedback); synchronous send with failure returned to caller (email outage breaks contact form/reply); store reply as draft only (customers never receive it).
**Consequences:** Tests assert acknowledgement and reply emails through the test sink. Contact data remains stored even if the email provider is unavailable.

---

## D67 — Notification preference scope

**Status:** Resolved · 2026-12-16
**Decision:** Transactional emails — email verification OTP, password reset, order placed/payment captured, out for delivery, delivered, cancelled/refund, refund processed, and contact acknowledgement/reply — are always sent regardless of `users.notifications_enabled`. The preference flag only gates optional/marketing emails.
**Alternatives:** honor `notifications_enabled` for order updates too (customers could miss delivery/refund information); ignore the preference entirely (misleading toggle).
**Consequences:** The preference endpoint and UI keep working for optional/marketing communications, and its contract description states the scope. Tests verify transactional emails still send when the flag is false and optional/marketing emails are suppressed.

---

## D68 — Best-effort async notification delivery

**Status:** Resolved · 2026-12-16
**Decision:** Notifications are rendered by the `Notifier` interface and delivered by a sender selected by `EMAIL_DRIVER` (`log` dev/test sink, `resend`, `smtp`). After the database transaction commits, the event is enqueued to a bounded async worker; delivery failures are logged and never roll back the committed request. The `log` driver records rendered emails to the structured log/test sink for assertions. This is best-effort: there is no durable outbox or retry queue in MVP, so a process crash between commit and send may drop an email while order state remains authoritative.
**Alternatives:** synchronous send in the request path (latency and failure coupling); transactional outbox table with retries (more robust, deferred as extra complexity); unbounded goroutine per email (resource risk).
**Consequences:** API responses stay fast and independent of SMTP/provider availability. Tests swap the sender sink via config and assert rendered templates, including HTML escaping.

---

## D69 — Order and refund email events

**Status:** Resolved · 2026-12-16
**Decision:** Customers receive emails for:
- payment captured → order placed (once per order, never at `pending_payment` checkout),
- `out_for_delivery`,
- `delivered`,
- `cancelled` (including refund confirmation when cancellation issued a refund),
- any processed refund (admin full or partial).
No order email is sent for `pending_payment` or the `confirmed`/`preparing` transitions.
**Alternatives:** email every status transition (noisy); only placed and delivered (misses out-for-delivery, cancellation and refund outcomes).
**Consequences:** Tests assert each selected event triggers one email and that no duplicate placed email is sent when both verify and webhook capture payment. Email content is rendered from the order snapshot and refund data.

---

## D70 — Contact triage and reply state

**Status:** Resolved · 2026-12-16
**Decision:** #87 allows free status changes among `new`, `read`, `replied` and `closed` (invalid values → `400 VALIDATION_ERROR`), plus `adminNote` updates. #88 validates `message` (1–5000 chars), enqueues the reply email, and atomically sets `status='replied'`, `replied_at` and `replied_by_user_id` even if async delivery later fails (logged). Unknown message ids return `404 NOT_FOUND`; all admin mutations are audit-logged.
**Alternatives:** strict `new → read → replied → closed` ordering (unnecessary friction for a small inbox); reply-only status changes (admins could not reopen/close messages).
**Consequences:** Contact inbox tests cover free transitions, invalid status, note updates, reply metadata, audit rows and 404s.

---

## D71 — Dashboard date ranges and timezone

**Status:** Resolved · 2026-12-16
**Decision:** Dashboard ranges use `Asia/Kolkata` calendar boundaries. `today` runs from today 00:00 IST to now; `7d` and `30d` cover the last 7/30 IST calendar days including today. `range` defaults to `today`; invalid values return `400 VALIDATION_ERROR`.
**Alternatives:** rolling 24h/7×24h/30×24h windows from the current instant (harder to reconcile with daily reports); UTC calendar boundaries (shifts “today” by 5:30 hours for the restaurant).
**Consequences:** Dashboard SQL converts `placed_at` to the restaurant timezone for day bucketing. Tests seed orders around IST midnight to prove range boundaries.

---

## D72 — Dashboard metric basis

**Status:** Resolved · 2026-12-16
**Decision:** Dashboard metrics are anchored on `placed_at` within the selected range and include paid orders only (all statuses except `pending_payment`; later-cancelled paid orders are included):
- `ordersCount` = count of all paid orders placed in range;
- `revenuePaise` = net collected (sum of paid order `totalPaise` minus processed refunds for those orders);
- `averageOrderValuePaise` = `revenuePaise / ordersCount`, rounded to nearest integer paise, `0` when no orders;
- `statusCounts` and `paymentStatusCounts` = all paid orders in range grouped by current status/payment status;
- `topProducts` = top 5 products by quantity from non-cancelled paid orders in range, with `revenuePaise` = line total;
- `newContactMessages` = all-time count of contact messages currently `status='new'` (inbox backlog, not range-filtered).
**Alternatives:** gross revenue ignoring refunds (overstates collected money); excluding cancelled orders from counts/revenue/AOV (hides operational churn); range-filtered new-contact count (loses current backlog visibility).
**Consequences:** Dashboard queries join payments/refunds for net revenue and exclude `pending_payment` everywhere. Tests verify exact figures for today/7d/30d, refunds, cancelled paid orders, unpaid exclusions and backlog count.

---

## D73 — Admin order list and detail payloads

**Status:** Resolved · 2026-12-16
**Decision:** Add admin-specific contract schemas: `AdminOrderCustomer` (`id`, `fullName`, `email`, `phone`), `AdminOrderSummary` (`OrderSummary` + `customer`), `AdminOrderListResponse`, `AdminOrderDetail` (`Order` + `customer` + `payments`), and `AdminOrderResponse`. `GET /admin/orders` returns `AdminOrderListResponse`; `GET /admin/orders/{id}` returns `AdminOrderResponse`. Customer-facing `OrderSummary`/`Order` schemas remain unchanged.
**Alternatives:** extend shared `OrderSummary`/`Order` with optional admin fields (leaks admin-only customer/payment shape into customer responses); keep existing schemas and make the admin UI join customer/payments itself (contradicts the operator workflow).
**Consequences:** Admin endpoints expose customer contact and payment attempts directly; contract tests assert admin and customer order representations remain separate.

---

## D74 — Admin order search and date filters

**Status:** Resolved · 2026-12-16
**Decision:** On `GET /admin/orders`, `q` is trimmed, must be at least 2 characters when present, and matches case-insensitively as a substring over order number and customer name/email/phone. `from`/`to` are inclusive IST calendar days on `placed_at`; `from > to` returns `400 VALIDATION_ERROR`. Paid-only visibility (D61) applies regardless of filters.
**Alternatives:** date filters on `created_at` (includes pre-payment creation time rather than placement time); exact-only search on order number/email (awkward for phone/name searches).
**Consequences:** Indexes include `(placed_at DESC)`; admin order list tests cover substring search, IST boundaries, invalid ranges, pagination and unpaid exclusions.

---

## D75 — Admin status update notes and cancellation reason

**Status:** Resolved · 2026-12-16
**Decision:** `PATCH /admin/orders/{id}/status` accepts an optional `note`: trimmed, max 500 characters, blank/whitespace stored as `null`, written to `order_status_history.note`. When the target status is `cancelled`, the note is also copied into `orders.cancellation_reason`; over 500 characters returns `400 VALIDATION_ERROR`.
**Alternatives:** store the note only in status history (loses cancellation context on the order record); never write admin notes to `cancellation_reason`; uncapped text.
**Consequences:** Admin cancellation populates the same reason field customers see; tests cover note trimming, length validation, history storage and cancellation-reason copy.

---

## D76 — Manual payment-status correction (#59)

**Status:** Resolved · 2026-12-16
**Decision:** `PATCH /admin/orders/{id}/payment-status` requires `note` (trimmed, 1–500 characters; missing/blank/too long → `400 VALIDATION_ERROR`) and accepts any `paymentStatus` enum value on admin-visible paid orders (unpaid `pending_payment` orders return `404`). It updates only `orders.payment_status` and writes an audit log entry; it never creates or modifies `payments` or `refunds` rows, never issues a refund, and never changes the order status.
**Alternatives:** optional note (weaker audit trail); also mirroring the corrected status onto the latest payment row (fabricates provider ledger state); restricting adjustments to specific statuses.
**Consequences:** `PaymentStatusUpdateRequest` requires `note` (1–500 chars). Tests verify validation, audit rows, untouched payment/refund rows, unchanged order status and absence of COD paths.

---

## D77 — Admin customer management (#82–#84)

**Status:** Resolved · 2026-12-16
**Decision:** `GET /admin/users` lists non-deleted accounts only (all roles unless `role` filters); `q` is trimmed, min 2 chars, case-insensitive substring over name/email/phone. `orderCount` counts paid orders (any status except `pending_payment`); `lifetimeValuePaise` is net collected (non-cancelled paid order totals minus processed refunds). `GET /admin/users/{id}` returns new `AdminUserDetail` = `AdminUser` + `addressesCount` + `recentOrders` (latest 5 paid order summaries); deleted/anonymized accounts return `404`. `PATCH /admin/users/{id}` updates `role` and/or `isBlocked` (at least one field), revokes all refresh sessions when blocking or demoting an admin, and rejects self-block, self-demotion, or removing/blocking the last active admin with `422 INVALID_STATE`. Auth middleware re-checks the user row on every request; blocked login returns `403 FORBIDDEN`. All admin mutations are audit-logged.
**Alternatives:** include deleted accounts (clutters active list); omit address count/recent orders from detail (less useful support view); allow self/last-admin changes (can lock out all administrators); `409 CONFLICT` for guards (we reserve `422 INVALID_STATE` for business-rule state failures).
**Consequences:** Contract adds `AdminUserDetail`/`AdminUserDetailResponse`, `AdminUserUpdateRequest` has `minProperties: 1`, and `PATCH /admin/users/{id}` documents `422`. Tests cover search/filter/pagination, detail counts, blocking session revocation, immediate access rejection, guard errors and audit rows.

---

## D78 — Admin audit trail endpoint (#92)

**Status:** Resolved · 2026-12-16
**Decision:** Add active operation **#92** `GET /api/v1/admin/audit-logs` (new tag `Admin - Shared`), newest-first, returning `AuditLogListResponse` (`AuditLog` rows with `id`, `actorUserId`, `action`, `entityType`, `entityId`, `metadata`, `ip`, `createdAt`). Optional filters: exact `actorUserId`, `action`, `entityType`, inclusive IST calendar days `from`/`to` on `createdAt`, plus `page`/`limit`; `from > to` → `400 VALIDATION_ERROR`. Contract becomes **89 operations / 69 paths / 133 schemas**. `audit_logs` gets indexes `(created_at DESC)`, `(actor_user_id)`, `(entity_type, entity_id)`.
**Alternatives:** keep audit write-only in MVP (fails the M10 gate requirement to view the audit trail via API); add separate endpoints for each entity type (unnecessary).
**Consequences:** New schemas `AuditLog`, `AuditLogListResponse`; admin route RBAC tests cover 401/403, filters, pagination, date validation and audit rows produced by other mutations. Retired endpoint numbers remain unused; #92 is appended without renumbering existing operations.

---

## D79 — Category kinds and soft-deactivation

**Status:** Resolved · 2026-12-16
**Decision:** Built-in dynamic category slugs (`all`, `veg`, `non-veg`, `beverages`, `desserts`) keep fixed filter semantics; all new categories must be created with `kind=curated` (a custom `dynamic` category returns `400 VALIDATION_ERROR`). Built-in slugs cannot be renamed or retyped (`400 VALIDATION_ERROR`), and category `kind` is immutable. `DELETE /admin/categories/{id}` soft-deactivates any category (`isActive=false`, returns `204`) and preserves product memberships; it never returns `409` for attached products. `CategoryUpdateRequest` drops `kind`; `CategoryInput.kind` only allows `curated`; duplicate slugs return `409 CONFLICT`.
**Alternatives:** allow custom dynamic categories that match nothing publicly (creates dead filters); block deletion while products are attached with `409` (prevents simple deactivation); hard-delete empty categories (loses identity/history).
**Consequences:** Public dynamic categories remain predictable seeded filters. Curated categories can be deactivated/reactivated without losing their ordered product list. Tests cover custom dynamic rejection, built-in slug protection, soft-deactivation preserving memberships, duplicate slug `409` and `204` responses.

---

## D80 — Curated category membership (#67)

**Status:** Resolved · 2026-12-16
**Decision:** `PUT /admin/categories/{id}/products` works only on `kind=curated` categories; a dynamic category returns `422 INVALID_STATE`. The ordered `productIds` array replaces membership and sets `product_categories.sort_order` starting at 0. Duplicate product IDs or unknown/soft-deleted product IDs return `400 VALIDATION_ERROR`; an empty array clears membership (`200` with the category). Product create/update `categoryIds` may reference curated categories only (unknown/dynamic/duplicate IDs return `400 VALIDATION_ERROR`).
**Alternatives:** allow membership writes on dynamic categories (stored but has no public effect); silently dedupe duplicates and ignore unknown IDs (hides client bugs).
**Consequences:** `#67` documents `422`; `CategoryProductsRequest.productIds` enforces `uniqueItems`. Curated category membership tests cover dynamic `422`, ordering, duplicate/unknown/deleted `400`, empty clear, and immediate public `/menu/products?category=<slug>` visibility with cache/ETag invalidation.

---

## D81 — Product validation and ranking

**Status:** Resolved · 2026-12-16
**Decision:** Product create/update (`POST /admin/products`, `PATCH /admin/products/{id}`) applies these rules to the resulting product:
- Pizzas require boolean `isVeg`; `shape` is optional and defaults to `round`, accepting `round` or `square`. Beverages, sides and desserts must omit or null `shape` (non-null rejected with `400 VALIDATION_ERROR`); `isVeg` remains optional/nullable.
- `slug` matches `^[a-z0-9-]+$` and is unique (`409 CONFLICT` on duplicate); `name` is trimmed 1–120 characters; `description` ≤ 2000 characters; `imageUrl` is a non-empty rooted path or absolute `http(s)` URL; `basePricePaise ≥ 0`.
- `isPopular=true` requires a unique integer `popularRank ≥ 1`; otherwise `popularRank` must be null/omitted. `popularTag` is optional and ≤ 40 characters. `isRecommended=true` requires a unique integer `recommendationRank ≥ 1`; otherwise it must be null/omitted.
- `categoryIds` may reference curated categories only (unknown/dynamic/duplicate IDs → `400 VALIDATION_ERROR`).
**Alternatives:** allow tied ranks broken by `sortOrder`/`id` and flags without ranks (ambiguous ordering); validate only required fields/price (allows broken menus/invalid seeds).
**Consequences:** `ProductInput`/`ProductUpdateRequest` add lengths, minimum ranks and curated-only descriptions; `Product` schemas document rank/tag constraints. Tests cover pizza vs non-pizza shape/isVeg rules, slug conflict, text/price bounds, duplicate/missing ranks, popular tag length, curated-only category IDs, and partial update validation of the merged result.

---

## D82 — Toppings soft-disable and product allow-list

**Status:** Resolved · 2026-12-16
**Decision:** `DELETE /admin/toppings/{id}` soft-disables the topping (`isAvailable=false`, returns `204`), preserving the row and any `product_toppings` allow-list entries. Public endpoints omit unavailable toppings. Existing cart lines using an unavailable topping become unavailable warnings, are excluded from totals and blocked at checkout; historical order snapshots are untouched. `PUT /admin/products/{id}/toppings` is allowed only for pizzas (beverages, sides and desserts return `422 INVALID_STATE`); duplicate topping IDs are deduplicated, unknown topping IDs return `400 VALIDATION_ERROR`, and an empty array means all available toppings are allowed.
**Alternatives:** hard-delete unreferenced toppings and `409` referenced ones; keep existing cart lines valid at their old price (silently sells a disabled topping).
**Consequences:** `#78` documents `422`; `ProductToppingsRequest` documents pizza-only, dedupe, unknown-ID rejection and empty-all semantics. Tests cover soft-disable keeping allow-list rows, public omitting, cart line warning/exclusion/checkout block, order snapshot preservation, non-pizza `422`, duplicate dedupe and unknown `400`.

---

## D83 — Fixed core pricing options

**Status:** Resolved · 2026-12-16
**Decision:** `PUT /admin/pricing-options` is a full replacement that must include each of `sizes` = `small`, `medium`, `large` and `crusts` = `thin`, `thick` exactly once (missing, extra, renamed or duplicate slugs → `400 VALIDATION_ERROR`). `label`, `priceDeltaPaise ≥ 0` and `sortOrder` may be updated; all five options must remain active (`isActive=false` or omitted false → `400`; omitting defaults true). Slugs cannot be added, removed or renamed.
**Alternatives:** allow extra custom slugs with omitted ones deleted (cart lines referencing removed slugs become unavailable warnings — larger migration surface); free replacement with arbitrary slugs (breaks storefront choices).
**Consequences:** `PricingOptionInput.priceDeltaPaise` has `minimum: 0`; `PricingOptionsUpdateRequest` fixes array lengths (`3`/`2`) and documents core-slug equivalence. Tests cover valid label/delta/sort updates, missing/extra/duplicate/renamed slugs, negative delta, `isActive=false`, unaffected public options and immediate quote/catalog reflection.

---

## D84 — Admin image uploads removed (#81 retired)

**Status:** Resolved · 2026-12-16
**Decision:** Remove `POST /api/v1/admin/uploads` (#81), the `Admin - Uploads` tag and the `UploadResponse` schema. Retire endpoint number #81 (never reuse). No multipart upload handling, local/S3 storage driver, `uploads` package or `UPLOAD_*`/`S3_*` environment variables exist in MVP. Product, category and topping `imageUrl` fields remain non-empty string URLs pointing to existing static paths (e.g. `/Pizza/...`) or external hosts. This supersedes the admin-upload portion of D7 and the `#81` note in D36. Contract becomes **88 operations / 68 paths / 132 schemas**.
**Alternatives:** keep #81 with strict magic-byte sniffing and size limits (rejected by owner: "no image upload"); allow local/S3 storage only in production (still adds upload surface and drivers).
**Consequences:** `.env.example`, `plan.md`, READMEs, OpenAPI and tests must not mention or implement upload endpoints/storage drivers. Admin `imageUrl` validation still applies (non-empty, rooted path or absolute URL). Removal of a pre-release endpoint is recorded in `API_CHANGELOG.md`; no client consumed it.

---

## D85 — Restaurant settings validation (#90)

**Status:** Resolved · 2026-12-16
**Decision:** `PATCH /admin/settings` is a partial update requiring at least one field (`minProperties: 1`). Text fields are trimmed; `name`, `phone`, `email`, `addressLine1`, `city`, `state`, `postalCode`, `country` and `timezone` must be non-empty when supplied. Validate a real IANA `timezone`, valid `email`, 6-digit `postalCode`, `latitude` in −90..90, `longitude` in −180..180. `deliveryFeePaise`, `minOrderPaise` and `freeDeliveryThresholdPaise` must be ≥ 0; `freeDeliveryThresholdPaise` may be `null` to disable free delivery. `estimatedDeliveryMinutes ≥ 1`. `socialLinks` is a string→string map. `taxInclusive` must remain `true` in MVP (`false` → `400 VALIDATION_ERROR`) because `tax_paise=0` and prices are tax-inclusive. Every settings or opening-hours write bumps `restaurants.catalog_version`, so `/site/config` and public catalog ETags update immediately.
**Alternatives:** allow `taxInclusive=false` (stored but no tax calculation exists); accept arbitrary JSON social links; loose validation on only fees/timezone.
**Consequences:** `SettingsUpdateRequest` adds `minProperties: 1`, length/pattern/range constraints and `taxInclusive: true`; `#90` documents all rules and cache invalidation. Tests cover each validation failure, partial patch, catalog version bump, `/site/config` update and quote delivery-fee changes.

---

## D86 — Opening hours weekly replacement (#91)

**Status:** Resolved · 2026-12-16
**Decision:** `PUT /admin/settings/opening-hours` replaces the full weekly schedule: `hours` must contain exactly 7 entries, one per `dayOfWeek` 0–6 (missing or duplicate days → `400 VALIDATION_ERROR`). For `isClosed=true`, `opensAt` and `closesAt` must both be null; for `isClosed=false`, both must be valid `HH:MM` 24-hour times. `closesAt <= opensAt` means the window ends after midnight the next day; `opensAt == closesAt` returns `400`. One window per day (no split hours in MVP). A successful write bumps `restaurants.catalog_version`, immediately updating `/site/config` (`openingHours`, `isOpenNow`) and ETags.
**Alternatives:** multiple intervals per day (split hours — extra schema/UI/validation complexity); partial upsert with omitted days unchanged (less predictable full-week state).
**Consequences:** `OpeningHoursUpdateRequest.hours` sets `minItems: 7` / `maxItems: 7`; `OpeningHourInput` documents closed/open time rules. Tests cover 7-day success, missing/duplicate days, closed with non-null times, open with missing/invalid times, equal times, overnight wrap, cache/ETag and `isOpenNow` updates.

---

## D87 — Runtime API docs

**Status:** Resolved · 2026-12-16
**Decision:** Serve `GET /docs` (Swagger UI) and `GET /redoc` (ReDoc) from the embedded `backend/docs/openapi.yaml` with self-contained embedded assets (no CDN or external network fetches), unauthenticated, only when `APP_ENV != production`. When `APP_ENV=production`, both routes return `404`. Both routes live outside `/api/v1` and are not listed as OpenAPI paths (D95).
**Alternatives:** serve docs in production too (unnecessary public surface); load Swagger/ReDoc assets from a CDN (breaks offline/local use and adds a third-party request); repo-only docs with no runtime UI (weaker handoff for the frontend and staging reviewers).
**Consequences:** Router registration and asset embedding are conditional on environment. Tests cover `200` in development/staging and `404` in production, plus an embedded-spec drift check. `backend/README.md` and `plan.md` document `/docs` and `/redoc`.

---

## D88 — Metrics & profiling

**Status:** Resolved · 2026-12-16
**Decision:** Expose Prometheus text metrics at `GET /metrics` (outside `/api/v1`) only when `METRICS_ENABLED=true` (default `false`). When `METRICS_TOKEN` is non-empty, `GET /metrics` requires `Authorization: Bearer <token>` (constant-time comparison) and otherwise returns `401`. When `METRICS_ENABLED=false`, the route returns `404`. No `/debug/pprof` endpoints in MVP. `/metrics` is not part of `openapi.yaml` (D95).
**Alternatives:** always-on unauthenticated `/metrics` (reveals traffic shape and exposes metrics in every environment); adding pprof (unneeded profiling attack surface); skipping metrics entirely (loses basic request/latency visibility).
**Consequences:** `.env.example`, `internal/config` and router expose `METRICS_ENABLED` and `METRICS_TOKEN`. Tests cover disabled → `404`, enabled without token, enabled with matching/missing token, and metric output containing request counters/histograms. Standard Go/process collectors may be included.

---

## D89 — Logging, slow queries & readiness

**Status:** Resolved · 2026-12-16
**Decision:** JSON `slog` logs include request IDs for access logs, but logs never include `Authorization` or `Cookie` headers, request/response bodies, access/refresh tokens, passwords, OTP codes, emails or phone numbers. DB slow queries are logged at `WARN` when their duration exceeds `DB_SLOW_QUERY_MS` (default `500` ms; `0` disables), recording the normalized SQL statement and duration only — never bind arguments. `GET /readyz` checks PostgreSQL only; Redis stays optional/fail-open per D20 and never fails readiness.
**Alternatives:** log bound query args (leaks PII/credentials); mask emails/phones instead of omitting them (still risks leakage and log noise); include Redis in `/readyz` (a Redis blip would remove healthy fail-open instances from rotation).
**Consequences:** `.env.example` and config add `DB_SLOW_QUERY_MS`. Tests assert no sensitive fields in logs, slow-query `WARN` includes statement/duration without values, `0` disables the log, and `/readyz` still returns `200` when Redis is down while Postgres is up.

---

## D90 — CORS & trusted proxies

**Status:** Resolved · 2026-12-16
**Decision:** `CORS_ALLOWED_ORIGINS` is a comma-separated list of exact origins; credentialed CORS responses include `Vary: Origin`; wildcard `*` is not supported and causes startup validation failure. Vercel production and preview origins must be listed explicitly (no regex or wildcard origin setting). `TRUSTED_PROXIES` is a comma-separated list of trusted proxy IPs/CIDRs (default empty). When set, the client IP used by the rate limiter is derived from `X-Forwarded-For` only through trusted proxies; when empty, the direct peer address is used.
**Alternatives:** allow `*` with credentials (unsafe and rejected by browsers for credentialed requests); add a regex origin allowlist for Vercel previews (harder to reason about, risk of over-broad matching); omit trusted-proxy configuration (behind a platform proxy every client shares one rate-limit bucket).
**Consequences:** `.env.example` and config add `TRUSTED_PROXIES`; CORS setup fails fast on `*`. Tests cover exact-origin match, disallowed origin, `Vary: Origin`, `*` startup rejection, and client-IP extraction with/without trusted proxies.

---

## D91 — Deployment & CI/CD scope

**Status:** Resolved · 2026-12-16
**Decision:** Delivery is provider-agnostic: a multi-stage Dockerfile (Go 1.25 build stage → non-root alpine or distroless runtime with healthcheck) and a `docker-compose.yml` optional `api` profile. GitHub Actions CI (`backend-ci.yml`) runs `go vet ./...`, `go test -race ./...` with `postgres:16` + `redis:7` service containers, OpenAPI lint + drift check, `govulncheck ./...`, and a Docker image build. CI performs no registry push and has no deploy job. Deployment is documented as a manual runbook in `backend/docs/deployment.md` covering Railway/Render/Fly.io/VPS + managed PostgreSQL, migrations/seed steps, env/secret list, HTTPS/secure cookie settings, exact CORS origins, mock webhook URL `POST /api/v1/payments/webhook/mock`, backup/restore and rollback.
**Alternatives:** add GHCR push + deploy workflows now (requires cloud credentials/repo settings not available and would lock a hosting choice); provider-specific config files (prematurely commits the owner to one host).
**Consequences:** No secret-dependent deploy steps in CI; the image builds and runs locally with an env file. The runbook covers migrations/backup/restore. CI remains green from M1 onward and expands with the M12 jobs.

---

## D92 — Security checks & headers

**Status:** Resolved · 2026-12-16
**Decision:** All responses include `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY` and `Referrer-Policy: no-referrer`. API responses include `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'` (non-prod docs HTML uses a docs-appropriate policy permitting its own embedded assets). `Strict-Transport-Security` is sent only in production over HTTPS. `Cache-Control: no-store` is sent on auth, user, address, cart, order, payment, contact and admin responses; public `/site/config` and `/menu/*` keep their ETag + `Cache-Control` caching rules (D46). CI includes a required `govulncheck ./...` job, and Dependabot updates `gomod` and `github-actions` weekly.
**Alternatives:** minimal headers only (weaker browser protections); skip Dependabot (manual dependency upkeep); disable caching on public catalog too (loses ETag/304 behavior).
**Consequences:** Middleware sets and tests assert headers and cache policies on public vs private routes; Dependabot config and CI govulncheck job are added; docs routes use a separate CSP so embedded UI assets still render.

---

## D93 — Post-deploy smoke test

**Status:** Resolved · 2026-12-16
**Decision:** Add `backend/cmd/smoke` (Go command) run against `SMOKE_BASE_URL` with admin credentials (`ADMIN_EMAIL`/`ADMIN_PASSWORD`) and a seeded verified smoke customer (`SMOKE_EMAIL`/`SMOKE_PASSWORD`). It checks `/healthz`, `/readyz`, `/site/config`, `/menu/products`, `/menu/products/:slug`, `/pricing/quote`, logs in as admin and reads dashboard/orders, logs in as the smoke customer, ensures a Delhi default address, adds an item to the cart, creates an order (`POST /orders`), creates a mock payment intent (`POST /orders/:id/payments`), verifies it (`POST /payments/verify` with `providerOrderId`/`providerPaymentId`), and confirms the order is `placed` via order detail/tracking. `cmd/seed` creates/updates the verified smoke customer only when both `SMOKE_EMAIL` and `SMOKE_PASSWORD` are set and refuses when `APP_ENV=production`. No OTP bypass endpoint exists; smoke output redacts tokens and secrets and exits non-zero on first failure with a step report.
**Alternatives:** public + admin-only smoke checks (does not prove paid-order flow); register a fresh user each run (would require mailbox/log access or an OTP bypass — fragile and adds attack surface); drive the paid step through the signed webhook (covered by integration tests; `/payments/verify` is the primary client flow).
**Consequences:** `.env.example` adds `SMOKE_BASE_URL`, `SMOKE_EMAIL`, `SMOKE_PASSWORD`; `cmd/seed` gains the guarded smoke-customer step; `plan.md` T12.5 and READMEs document the smoke command and staging prerequisites.

---

## D94 — Frontend handoff scope

**Status:** Resolved · 2026-12-16
**Decision:** M12 delivers frontend handoff documentation and scaffolding only: `backend/docs/frontend-wiring.md` containing the complete mapping checklist (menu/category/product detail, toppings/sizes/crusts, orders/tracking, profile/addresses/settings, login + OTP verification with resend cooldown, contact form, authenticated cart + `/pricing/quote`, login-gated checkout with no guest cart/merge/checkout, footer/about from `/site/config`, recommendations, removal of guest tracking, server-calculated free-delivery display, images as URL paths only), `client-ui/.env.example` (`NEXT_PUBLIC_API_URL`), and a typed API client module skeleton under `client-ui/src/lib/api/` (fetch wrapper with `credentials: 'include'`, refresh handling and response types). Existing pages and components are not rewired in M12; full storefront integration is deferred to follow-up PRs after owner sign-off. The end-to-end paid order flow is verified via `cmd/smoke` against the API instead of a browser UI.
**Alternatives:** full storefront rewiring in M12 (large change touching many client files before backend sign-off); staged catalog-read conversion in M12 (more client churn and still leaves auth/cart/checkout/orders for later).
**Consequences:** The M12 completion gate requires the wiring guide checklist, `.env.example`, and a type-checking client scaffold with unchanged page behavior; `client-ui/` visuals stay untouched. Follow-up wiring PRs are outside the M12 gate.

---

## D95 — OpenAPI scope for ops routes

**Status:** Resolved · 2026-12-16
**Decision:** `backend/docs/openapi.yaml` remains scoped to the API surface: `/api/v1/*` plus `/healthz` and `/readyz` (#1, #2). `/docs`, `/redoc` and optional `GET /metrics` are operational/documentation routes documented in `plan.md` and READMEs only and are not added to OpenAPI. Contract counts stay **88 operations / 68 paths / 132 schemas**; M12 adds no `API_CHANGELOG.md` entry.
**Alternatives:** add ops routes to the contract (inflates endpoint counts with non-client routes and mixes infrastructure endpoints into the client contract).
**Consequences:** OpenAPI lint and count checks remain unchanged; M12 tests verify docs/metrics routes at the HTTP level without touching the contract file.

---

## Template for new decisions

```markdown
## D14 — <title>

**Status:** Proposed | Resolved | Deferred · YYYY-MM-DD
**Decision:** <what will be done, precisely enough to implement>
**Alternatives:** <what was rejected and why>
**Consequences:** <wire contract, schema, tests, or module impact>
```
