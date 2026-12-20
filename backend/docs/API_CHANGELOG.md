# API Changelog

Contract: [`openapi.yaml`](./openapi.yaml) · Human summary: [`../../plan.md`](../../plan.md) §4 · Decisions: [`decisions.md`](./decisions.md)

All notable changes to the **HTTP contract** are recorded here. Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versioning follows the contract's `info.version` and is **not** semver of the Go module.

## Versioning rules

| Change | Version bump | Notes |
| --- | --- | --- |
| New endpoint, new optional request field, new response field, new enum value clients can ignore | **minor** (`1.1.0`) | Additive; old clients keep working |
| Removing/renaming a field or endpoint, changing a type/format, new required request field, tightening validation on existing input, changing auth requirements, changing status codes | **major** (`2.0.0`) | Requires a frontend migration |
| Description, example, tag, docs-only fixes | **patch** (`1.0.1`) | No client impact |

Every PR that touches `openapi.yaml` must add an entry under `[Unreleased]`. On release, move entries under the new version with the date.

## Conventions that changed in 1.0.0 (baseline)

- Base URL: `http://localhost:8080` locally; business routes under `/api/v1`, probes at `/healthz` and `/readyz`.
- Money: integer **paise** (INR), never floats. `₹299` is `29900`.
- Timestamps: ISO-8601 UTC strings.
- Error envelope: `{"error": {"code": "...", "message": "...", "details": ...}, "requestId": "..."}`.
- Pagination: `page` (1-based) + `limit`, response `meta: {page, limit, total, totalPages}`.
- Auth: `Authorization: Bearer <accessToken>`; refresh token in the HttpOnly `refresh_token` cookie (JSON only for `X-Client-Type: native`); **all cart and order routes require a bearer token**.
- First sign-in: 6-digit email OTP via `POST /auth/verify-email`; afterwards email + password only.
- Product references accept a UUID or slug.
- Admin routes require `role=admin` and live under `/api/v1/admin/*`.

---

## [Unreleased]

### Breaking (pre-release — folded into 1.0.0 before the first tagged release)

`1.0.0` was authored on 2026-12-16 and never consumed by a client. The breaking identity and account changes below would normally require `2.0.0`; both they and the catalog additions are folded into the initial baseline instead of shipping a version no one used.

- **Removed** `POST /api/v1/cart/merge` (#41) and the `cartToken` security scheme / `X-Cart-Token` header. There is no guest cart.
- **Removed** `GET /api/v1/orders/track` (#48) and guest order lookup by order number + email/phone.
- **Removed** `POST /api/v1/users/me/avatar` (#19), the `AvatarResponse` schema and the `avatarUrl` field. Users cannot upload images; the avatar is a preset key (D36).
- **Removed** `POST /api/v1/admin/uploads` (#81), the `Admin - Uploads` tag and the `UploadResponse` schema. No admin image uploads or storage drivers exist in MVP (D84); #81 is retired and never reused.
- **Changed** admin catalog/request validation in M11: categories, products, toppings, pricing options, settings and opening hours are tightened per D79–D86 (see below).
- **Removed** `Cart.cartToken`, `Order.contact` and the `contact` field of `OrderRequest`; `Order.userId` is now required and non-null.
- **Changed** every `/cart` and `/orders` operation to require `bearerAuth` (`401` when anonymous).
- **Changed** `User`, `RegisterRequest` and `UpdateUserRequest` to expose `avatarKey` (required on `User`) instead of `avatarUrl`, and to accept an optional `gender` enum (`male`/`female`/`other`) (D37).
- **Changed** `POST /auth/register` to return `201 RegisterResponse` (`{user, verificationRequired:true}`) with **no session**; it no longer returns `AuthResponse`.
- **Changed** `POST /auth/login` to return `403 EMAIL_NOT_VERIFIED` with no cookie while the email is unverified.
- **Changed** `POST /auth/verify-email` to accept `{email, code}` and return `AuthResponse`; `VerifyEmailRequest.token` and `VerifiedResponse` are gone.
- **Changed** `POST /auth/resend-verification` to accept `{email}` publicly (no bearer token).
- **Added** error codes `EMAIL_NOT_VERIFIED` and `INVALID_CODE`; `AuthSession.refreshToken` is now described as native-client-only.
- **Removed** COD: `OrderRequest.paymentMethod` and `Order.paymentMethod` now allow only `online` (D60).
- **Changed** `provider` enums to `mock` only: webhook path parameter, `CreatePaymentRequest.provider`, `Payment.provider`, `PaymentIntent.provider`, and the admin payments provider filter (D60/D64).
- **Changed** the webhook signature header from `X-Razorpay-Signature` to `X-Webhook-Signature` (HMAC over the raw body; D64).
- **Changed** `POST /orders` to always create a `pending_payment` order and a `created` payment record; an order becomes `placed` only after mock payment capture (D61).

### Added / Changed (pre-release — folded into 1.0.0)

Catalog read decisions (M5):

- **Added** `SiteConfig.isOpenNow` and `RestaurantInfo.timezone` (also `RestaurantSettings.timezone` and `SettingsUpdateRequest.timezone`).
- **Added** `ETag` and `Cache-Control` response headers plus a `304 NotModified` response to `GET /site/config` and all public `/menu/*` reads.
- **Changed** `GET /menu/products` defaults: `limit` is now 50 (max 100), and `q` is trimmed with a minimum length of 2 characters.
- **Changed** `GET /menu/recommendations`: `limit` is capped at 12 and the ordering (popular, then same category, deterministic) is documented.
- **Documented** that `GET /menu/products/{slug}` returns `200` with `isAvailable:false` for an unavailable product; `404` is only for unknown or deleted slugs.

Pricing and cart decisions (M6):

- **Added** `Cart.warnings` and the `CartWarning` schema. Unavailable lines stay in `items` with `isAvailable:false` and are excluded from totals.
- **Added** `minOrderPaise` and `amountToMinOrderPaise` to `Quote` and `Cart`.
- **Added** the `MIN_ORDER_NOT_MET` error code and documented the checkout `422` for a subtotal below the restaurant minimum.
- **Documented** that pizza lines require `size` + `crust` while beverages/sides/desserts must omit them; topping IDs are deduplicated and capped at 10; carts cap at 50 lines and quantity 20.
- **Confirmed** there is no client-supplied expected total; `PRICE_CHANGED` is documented but not raised in MVP.

Order lifecycle and delivery-area decisions (M7):

- **Added** the `DELIVERY_AREA_NOT_SERVICEABLE` error code and documented `422 DELIVERY_AREA_NOT_SERVICEABLE` on `POST /orders`, `POST /addresses` and `PATCH /addresses/{id}`: only Delhi addresses (`state` Delhi/New Delhi and `postalCode` starting with `110`) are accepted. Updated `AddressInput` and `AddressUpdateRequest` descriptions.
- **Documented** order numbers use the restaurant timezone (`Asia/Kolkata`) date for `PZYYYYMMDD-NNN` and the daily sequence resets at local midnight.
- **Documented** `POST /orders/{idOrNumber}/cancel` allows only `pending_payment`, `placed` and `confirmed`; `preparing` and later (or already `cancelled`) return `422 INVALID_STATE`. The cancellation `reason` is optional free text (max 500 characters), stored nullable; the admin status transition description now lists the state map without `preparing → cancelled`.
- **Documented** `POST /orders/{idOrNumber}/reorder` works for any owned order: it returns `200` with the cart and `warnings` for skipped unavailable items, and `409` only when no line is available.
- **Documented** `Idempotency-Key` is optional on checkout; when supplied, a replay within 24 hours returns the same order. Without a key each call creates a new order.
- **Added** descriptions clarifying `estimatedDeliveryAt` is computed once at placement (`placedAt + estimatedDeliveryMinutes`) and never recalculated.

Payment and refund decisions (M8):

- **Changed** checkout and payment descriptions: all orders are paid upfront through the mock provider (`paymentMethod=online`, no COD). `POST /orders` creates a `pending_payment` order plus a `payment` record; #50 creates a mock intent (`provider=mock`, placeholder `publicKeyId`); #51 verify succeeds when `providerOrderId` matches and `providerPaymentId` is non-empty (signature ignored by mock) and captures payment, moving the order to `placed` with `placedAt` and the fixed `estimatedDeliveryAt`.
- **Changed** #52 webhook description for the mock provider, `POST /api/v1/payments/webhook/mock` with `X-Webhook-Signature` (HMAC over raw body) and idempotent `payment.captured` / `payment.failed` / `refund.processed` handling.
- **Documented** paid-only visibility: admin dashboard/list exclude unpaid `pending_payment` orders and admin order detail returns `404` for them (customer-only).
- **Changed** `POST /orders/{idOrNumber}/cancel` description: cancelling `pending_payment` issues no refund; cancelling a paid order in `placed`/`confirmed` immediately issues a full refund under the mock provider; cancellation once `preparing`/`out_for_delivery`/`delivered` is refused with no refund.
- **Changed** admin status transitions description to operate on paid orders only (`pending_payment → placed` happens only through payment capture), and admin cancellation in `placed`/`confirmed` triggers an immediate full refund.
- **Changed** `POST /admin/orders/{id}/refunds`: allowed only in `placed`/`confirmed`, processed immediately under mock (`processed`), full remaining captured when `amountPaise` is omitted, partial up to remaining captured, `422` on over-refund or once `preparing`/`out_for_delivery`/`delivered`.
- **Changed** `PATCH /admin/orders/{id}/payment-status`: manual reconciliation with an audit note, does not create a refund; COD does not exist.

Contact and notification decisions (M9):

- **Documented** `POST /contact`: strict subject whitelist (`General enquiry`, `Order support`, `Catering & events`, `Feedback`, `Partnership`, matched case-insensitively and stored canonical; anything else returns `400 VALIDATION_ERROR`), sender IP storage, 5/min/IP rate limit, and a best-effort async acknowledgement email enqueued after commit (D65/D66/D68).
- **Documented** admin contact inbox: #87 allows free status changes among `new`/`read`/`replied`/`closed`; #88 replies are emailed best-effort async, always mark `status="replied"` with `repliedAt` and reply metadata, and still succeed if delivery fails; mutations are audit-logged (D66/D70).
- **Documented** notification preference scope on `User.notificationsEnabled`, `PreferencesRequest.notificationsEnabled` and `PATCH /users/me/preferences`: the flag gates optional/marketing emails only; transactional auth, order and refund emails are always sent (D67).
- No operation or schema shape changes (88 operations / 68 paths / 124 schemas unchanged).

Admin operations decisions (M10):

- **Added** `GET /api/v1/admin/audit-logs` (#92, tag `Admin - Shared`) plus `AuditLog` and `AuditLogListResponse`; newest-first pagination with `actorUserId`, `action`, `entityType`, IST `from`/`to` (inclusive), `page`, `limit` filters; `from > to` → `400` (D78).
- **Added** `AdminOrderCustomer`, `AdminOrderSummary`, `AdminOrderListResponse`, `AdminOrderDetail` and `AdminOrderResponse`; `GET /admin/orders` (#56) now returns `AdminOrderListResponse` and `GET /admin/orders/{id}` (#57) now returns `AdminOrderResponse` with customer contact and payments. Customer `OrderSummary`/`Order` schemas are unchanged (D73).
- **Added** `AdminUserDetail` and `AdminUserDetailResponse`; `GET /admin/users/{id}` (#83) now returns `AdminUserDetailResponse` with `addressesCount` + latest 5 paid `recentOrders` (D77). `AdminUserUpdateRequest` requires at least one field, and `PATCH /admin/users/{id}` (#84) documents `422 INVALID_STATE` for self/last-admin guards.
- **Changed** `PaymentStatusUpdateRequest`: `note` is now **required** (string, 1–500 chars, trimmed); #59 updates `orders.payment_status` + audit log only and never touches payment/refund rows or order status (D76).
- **Changed** `OrderStatusUpdateRequest.note`: max 500 chars, trimmed; copied to `orders.cancellationReason` when cancelling (D75).
- **Documented** dashboard IST ranges/metrics (D71/D72), admin order search/date filters (D74), admin user search/lifetime value (D77), and `PATCH /admin/orders/{id}/payment-status` behavior (D76).
- **Documented** blocked-account login as `403 FORBIDDEN` with no session (D77).
- Contract now **88 operations / 68 paths / 132 schemas** (new #92 + 9 schemas, minus retired #81 + `UploadResponse`).

Admin content decisions (M11):

- **Removed** `POST /api/v1/admin/uploads` (#81), tag `Admin - Uploads`, schema `UploadResponse`, and all admin upload/storage-driver requirements. `imageUrl` fields remain non-empty rooted paths or absolute URLs; no upload endpoint or `UPLOAD_*`/`S3_*` env vars exist (D84).
- **Changed** category schemas/operations (D79): `CategoryInput.kind` allows only `curated`; `CategoryUpdateRequest` drops `kind`; built-in dynamic slugs (`all`, `veg`, `non-veg`, `beverages`, `desserts`) are reserved/immutable (`400`); duplicate slug returns `409` on PATCH; `DELETE /admin/categories/{id}` soft-deactivates (`204`) preserving memberships and no longer documents `409`.
- **Changed** `PUT /admin/categories/{id}/products` (#67, D80): curated-only (dynamic → `422 INVALID_STATE`), ordered `productIds` set `sort_order` from 0, duplicates/unknown/deleted IDs → `400`, empty clears; `CategoryProductsRequest.productIds` is unique; product `categoryIds` are curated-only.
- **Changed** `ProductInput` / `ProductUpdateRequest` / `Product` constraints and descriptions (D81): `name` 1–120, `description` ≤ 2000, non-empty `imageUrl`, ranks ≥ 1 with flag/null rules, `popularTag` ≤ 40, pizza vs non-pizza `isVeg`/`shape` rules, curated-only `categoryIds`.
- **Changed** `DELETE /admin/toppings/{id}` (#77, D82): soft-disable (`isAvailable=false`, `204`), row/allow-list preserved, public omission, cart lines using it become unavailable warnings/excluded/blocked, order snapshots untouched. `PUT /admin/products/{id}/toppings` (#78): pizza-only (`422 INVALID_STATE`), duplicate IDs deduped, unknown IDs → `400`, empty = all available toppings.
- **Changed** `PUT /admin/pricing-options` (#80, D83): fixed core sets — `sizes` = `small`/`medium`/`large` and `crusts` = `thin`/`thick` exactly once each (array `minItems`/`maxItems` 3 and 2), missing/extra/duplicate → `400`, `priceDeltaPaise` ≥ 0, all five remain active, update only `label`/`priceDeltaPaise`/`sortOrder`.
- **Changed** `SettingsUpdateRequest` and `PATCH /admin/settings` (#90, D85): `minProperties: 1`; trimmed/non-empty text constraints, 6-digit `postalCode`, lat/lng bounds, valid IANA timezone/email, `taxInclusive` enum `[true]`, threshold nullable/≥ 0, string-map `socialLinks`, bumps `catalog_version` for immediate `/site/config`/ETag updates.
- **Changed** `OpeningHoursUpdateRequest` / `OpeningHourInput` and `PUT /admin/settings/opening-hours` (#91, D86): exactly 7 entries one per day 0–6, closed requires null times, open requires both `HH:MM`, `closesAt <= opensAt` closes next day, equal times invalid, no split hours; bumps `catalog_version` immediately.
- Contract now **88 operations / 68 paths / 132 schemas**.

---

## [1.0.0] — 2026-12-16

### Added

- Initial OpenAPI 3.1 contract for the Pizzaiolo backend, generated from the endpoint catalog in `plan.md` §4: **88 operations across 68 paths**, 132 reusable schemas, and standard error responses (`BadRequest`, `Unauthorized`, `Forbidden`, `NotFound`, `Conflict`, `Unprocessable`, `RateLimited`, `InternalError`).
- **System (3):** `GET /healthz`, `GET /readyz`, `GET /api/v1/site/config`.
- **Auth (13):** register, login, refresh, logout, current session (`/auth/me`), verify email with OTP, resend verification, forgot password, reset password, change password, list sessions, revoke one session, and the documented social-login route that returns `501` until M12.
- **Users (4):** profile read/update, preferences read/update, delete account (preset `avatarKey` only, no upload).
- **Addresses (6):** list, create, read, update, delete, set default.
- **Menu (7):** categories, products (list/filter/search), product detail, toppings, customization options (sizes/crusts), recommendations.
- **Pricing (1):** `POST /api/v1/pricing/quote` — authoritative server-side pricing (D1, D2, D5).
- **Cart (5):** read, clear, add/update/remove item — authenticated customers only (D29).
- **Orders (7):** create (authenticated only, upfront mock payment via `online`), list mine, active order, detail/track by ID or order number, cancel, reorder (D28).
- **Payments (4):** create/retry payment intent, verify payment, webhook receiver, payment status for an order.
- **Contact (1):** submit contact message.
- **Admin (37):** dashboard stats; order list/detail/status/payment-status/refunds; payment and refund ledgers; category CRUD + product membership; product CRUD + availability + allowed toppings; topping CRUD; pricing options read/replace; customer list/detail/update; contact inbox read/update/reply; restaurant settings + opening hours; audit log listing (#92). No image upload endpoint (#81 retired).
- Security schemes `bearerAuth` and `refreshCookie`; email OTP verification and authenticated-only ordering documented per operation (D28–D30).
- `backend/docs/redocly.yaml` so the contract lints clean (localhost and probe 4xx rules scoped off).

### Notes

- Coupons, social OAuth and an admin UI are intentionally absent (D10, D11, D13).
- The contract is the source of truth for M1–M12; implementation must conform, not the reverse.
