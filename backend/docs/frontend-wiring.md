# Frontend Wiring Guide (M12 Handoff)

> **Status update:** Storefront integration in `client-ui/` has been implemented (`SessionProvider`, `SiteConfigProvider`, `CartProvider` with quote-backed guest cart & login merge, `/`, `/cart`, `/checkout`, `/login`, `/reset-password`, `/orders`, `/orders/[idOrNumber]`, `/profile`, `/about`, and `/contact`). The mapping checklist below is preserved as the reference for API integration and contracts.

What already exists from M12:

- `client-ui/.env.example` with `NEXT_PUBLIC_API_URL=http://localhost:8080`.
- `client-ui/src/lib/api/` — hand-written response/request types (`types.ts`), a fetch wrapper with `credentials: 'include'` and single-flight cookie refresh (`client.ts`), and typed endpoint helpers for the public/customer surface (`endpoints.ts`). Type-checks with `npx tsc --noEmit`.
- The API contract is [`openapi.yaml`](openapi.yaml) (source of truth) and the end-to-end paid-order flow is verified against the API by `cmd/smoke` (see [`deployment.md`](deployment.md)), not by a browser UI.

## 1. Configuration and session model

1. Copy `client-ui/.env.example` to `.env.local` and set `NEXT_PUBLIC_API_URL` to the API origin (no trailing slash). Local default is `http://localhost:8080`; production is the deployed HTTPS API URL.
2. **Login is mandatory for all account, cart, order and tracking features.** There is no guest cart, no guest checkout, no cart merge and no public order tracking endpoint. Remove any guest-cart/tracking assumptions (including the `localStorage` cart) when wiring.
3. **Access token in memory, refresh token in an HttpOnly cookie.** Call `endpoints.auth.login(...)`, `auth.register(...)`, or `auth.verifyEmail(...)`; the scaffold stores the returned `accessToken` in memory and attaches `Authorization: Bearer <token>`. When a protected request gets `401`, `ApiClient` calls `POST /api/v1/auth/refresh` with `credentials: 'include'` (one shared in-flight refresh) and retries once. On app boot call `api.refreshSession()` (or `endpoints.auth.refresh()`) to restore a session from the refresh cookie, then `endpoints.auth.me()` / `endpoints.users.me()`.
4. **Cross-site cookies:** if the frontend (Vercel) and API are on different sites, the API must run with `COOKIE_SECURE=true` and `COOKIE_SAME_SITE=none`, and `CORS_ALLOWED_ORIGINS` must list the exact frontend origin(s) (see [`deployment.md`](deployment.md)). The fetch wrapper already sends `credentials: 'include'`.
5. **Errors:** non-2xx responses throw `ApiError` with `status`, `code`, `message`, `details`, `requestId`. Map `VALIDATION_ERROR` `details[{field, issue}]` to inline form errors; handle `401 UNAUTHENTICATED` by prompting login, `403 EMAIL_NOT_VERIFIED` by showing the OTP step, `429 RATE_LIMITED` with a retry message (`Retry-After` header), `422 DELIVERY_AREA_NOT_SERVICEABLE` / `MIN_ORDER_NOT_MET` on checkout/address forms, and `409 PRODUCT_UNAVAILABLE` by refreshing the cart.
6. **Money:** all prices are integer paise (`₹` = paise / 100). Never compute authoritative prices on the client; display server values from `/pricing/quote`, `/cart`, and orders.
7. **Images:** the API never accepts or serves uploaded image bytes. Render `imageUrl` values from API responses directly (they are existing static paths or full URLs), use existing `client-ui/public` assets, and use preset avatar keys only (`AVATAR_KEYS`) — there is no upload endpoint.

## 2. Mapping checklist

Work through these in order; each row is a checklist item for the follow-up wiring PRs.

### 2.1 Public catalog and menu

- [ ] **`client-ui/src/data/menu.ts` → API catalog.** Replace static `products`/`categories` imports with:
  - `GET /api/v1/menu/categories` (`endpoints.catalog.listCategories`) for dynamic/curated tabs (`all`, `veg`, `non-veg`, `beverages`, `desserts`, plus curated slugs) — respect `isActive`, `sortOrder`, `productCount`.
  - `GET /api/v1/menu/products` (`endpoints.catalog.listProducts`) with `category`, `diet=veg|non-veg`, `q` (2–120 chars), `sort=popular|price_asc|price_desc|name`, `availableOnly` (default `true`), `page`, `limit` (default 50, max 100). Use `meta` for pagination. Keep unavailable products visible with `isAvailable:false` when `availableOnly=false`; disable add-to-cart.
  - `GET /api/v1/menu/products/:slug` (`endpoints.catalog.getProduct`) for detail. `ProductDetail` includes `customization: {sizes, crusts, toppings}` and `allowedToppingIds`.
- [ ] **Home menu tabs/components:** `client-ui/src/app/(home)/components/menu-section.tsx`, `ProductCard.tsx`, `simple-product-card.tsx`, `topping-list.tsx`, `topping-card.tsx` consume API products/categories instead of `menu.ts`; map `imageUrl`, `basePricePaise`, `isVeg`, `shape`, `isAvailable`, `isPopular`/`popularTag`.
- [ ] **Popular picks:** `client-ui/src/app/(home)/components/popular-items.tsx` → `GET /api/v1/menu/popular?diet=all|veg|non-veg` (`PopularItem { rank, tag, product }`), preserving current filter tabs.
- [ ] **Customization options:** `client-ui/src/app/(home)/components/pizza-customize-dialog.tsx` → replace hardcoded `SIZES`, `CRUSTS`, `TOPPINGS` with `ProductDetail.customization.sizes`, `.crusts`, `.toppings` (plus `GET /api/v1/menu/options` / `GET /api/v1/menu/toppings` for global lists). Pizzas require `size` + `crust`; beverages/desserts/sides forbid them and reject toppings. Limit distinct toppings to 10; use `allowedToppingIds` (empty/omitted = all available). Compute the displayed unit price from `basePricePaise + size.priceDeltaPaise + crust.priceDeltaPaise + toppings[].pricePaise` for preview only; the server re-prices on quote/cart/checkout. Unavailable options/toppings cannot be selected; unknown/unavailable products show a clear message.
- [ ] **Recommendations:** `client-ui/src/app/cart/components/recommendations.tsx` → `GET /api/v1/menu/recommendations?exclude=<slug,...>&limit=1..12` (`endpoints.catalog.listRecommendations`), replacing any static recommendation list; exclude items already in the cart and refresh after cart changes.
- [ ] **Loading/error/empty states:** handle catalog fetch failures without crashing; keep existing skeleton/empty styling.

### 2.2 Site config (footer, header, about, contact info)

- [ ] **`GET /api/v1/site/config`** (`endpoints.catalog.getSiteConfig`) is unauthenticated and cached with ETag; fetch it in a shared provider/layout or per server component and pass data to:
  - `client-ui/src/components/custom/footer.tsx`: restaurant name/tagline/description, `socialLinks` (instead of `#`), per-day `openingHours` (D24 schedule: Mon–Thu 11:00–23:00, Fri–Sat 11:00–00:00, Sun 12:00–22:00; render `isClosed` days), phone (`restaurant.phone`), email (`restaurant.email`), address fields, and the free-delivery footer line from `freeDeliveryThresholdPaise` (hide when `null`).
  - `client-ui/src/components/custom/header.tsx`: restaurant selector/branding from config (single restaurant in MVP).
  - `client-ui/src/app/about/page.tsx`: restaurant description/tagline/address/contact/social links from config rather than hardcoded prose where the copy mirrors restaurant data.
  - `client-ui/src/app/contact/page.tsx`: phone/email/address and opening hours from config. **Fix stale copy (D24):** the phone card currently says `Mon – Sun: 11:00 AM – 11:00 PM`; replace it and the contact page hours/address copy (note it currently says "12 Silco Street" while the footer says "12 Slice Street") with values from `/site/config`.
  - Also use `isAcceptingOrders` to show a closed/not-accepting notice and disable checkout when false; `minOrderPaise`, `deliveryFeePaise`, `freeDeliveryThresholdPaise`, `estimatedDeliveryMinutes`, `currency` instead of hardcoded `45 mins`/`₹499`/₹49.
- [ ] **Contact form:** `client-ui/src/app/contact/components/contact-form.tsx` → `POST /api/v1/contact` (`endpoints.contact.submit`) with `{name, email, subject, message}`. The existing subject options already match the API whitelist (`General enquiry`, `Order support`, `Catering & events`, `Feedback`, `Partnership`) — keep them exact; do not show the success card until the API returns `201 {data:{id,status:"new"}}`. Handle `400` validation details (name ≤ 120, message ≤ 5000) and `429 RATE_LIMITED`.

### 2.3 Auth, login and OTP verification

- [ ] **Login form:** `client-ui/src/app/login/components/login-form.tsx` → `POST /api/v1/auth/login` (`endpoints.auth.login`) with `{email, password, rememberMe}`. On success the refresh cookie is set and the access token is stored in memory; redirect to the intended page (orders/cart/profile). Handle `403 EMAIL_NOT_VERIFIED` by transitioning into the OTP step, and generic `401`/`429` errors.
- [ ] **Registration + OTP step:** add/route a register flow (sign-up mode or separate page) calling `POST /api/v1/auth/register` (`{fullName, email, password, phone?, gender?, avatarKey?}`); it returns `{user, verificationRequired:true, resendAvailableInSeconds}` and **no session**. Then collect the 6-digit code and call `POST /api/v1/auth/verify-email` (`{email, code}`), which returns the first session and sets the refresh cookie. Support `POST /api/v1/auth/resend-verification` (`{email}`) with the server-provided 60-second cooldown (`resendAvailableInSeconds` on register; otherwise count down 60s) and handle generic `202`/`429` responses. Do **not** bypass OTP verification.
- [ ] **Session lifecycle:** call `POST /api/v1/auth/logout` (`endpoints.auth.logout`) to revoke the family and clear the client token; use `GET /api/v1/auth/me` for the current user; `GET/DELETE /api/v1/auth/sessions[/:sessionId]` for device management; `POST /api/v1/auth/change-password` (revokes other sessions, keeps current cookie); `POST /api/v1/auth/forgot-password` (generic `202`; emails `${SITE_URL}/reset-password?token=...`) and a new `/reset-password` page calling `POST /api/v1/auth/reset-password` (`{token, newPassword}`).
- [ ] **Optional future:** `POST /api/v1/auth/oauth/{provider}` is documented in the contract but **not implemented** (M12 T12.7 deferred). Do not wire social buttons until that module ships.

### 2.4 Profile, addresses and settings

- [ ] **`client-ui/src/app/profile/page.tsx` and `src/components/account/*`:**
  - `profile-summary.tsx` → `GET /api/v1/users/me` (or `GET /api/v1/auth/me`) for `fullName`, `email`, `phone`, `avatarKey`, `role`, `emailVerified`; `PATCH /api/v1/users/me` for profile edits (`fullName`, `phone` E.164/explicit null, `gender`, `avatarKey`). Email cannot be changed; avatar is a preset key only (map key to `/avatars/<key>` or existing asset; no uploads).
  - `account-settings.tsx` → `PATCH /api/v1/users/me/preferences` (`notificationsEnabled`, `language` `english|hindi|marathi`), `POST /api/v1/auth/change-password`, `GET/DELETE /api/v1/auth/sessions`, `DELETE /api/v1/users/me {password}` (then clear session and redirect home/login).
  - `delivery-addresses.tsx` → `GET/POST /api/v1/addresses`, `GET/PATCH/DELETE /api/v1/addresses/:id`, `PUT /api/v1/addresses/:id/default`. Enforce client-side hints for Delhi-only delivery (`state` Delhi/New Delhi, PIN starting `110`, 6 digits), max 5 active addresses, first address default; map `422 DELIVERY_AREA_NOT_SERVICEABLE` to the address form. Only offer city/state/PIN fields relevant to Delhi serviceability.
  - Preserve loading/error/empty states and existing layout.

### 2.5 Cart and pricing (authenticated only)

- [ ] **Replace `client-ui/src/lib/cart.ts` and `use-cart-count.ts` storage:** drop the `localStorage` `pizza-cart` guest cart (no guest cart/merge). Use the server cart behind login:
  - `GET /api/v1/cart` (never creates a cart row; absent cart returns empty arrays and snapshot config), `DELETE /api/v1/cart` (clears items, returns `204`), `POST /api/v1/cart/items` (`{productId, size?, crust?, toppingIds?, quantity?}`), `PATCH /api/v1/cart/items/:itemId` (`{quantity}` 0–20; 0 removes), `DELETE /api/v1/cart/items/:itemId` (returns updated cart).
  - Cart writes and reads require a signed-in customer; when signed out, show a sign-in prompt/link and never write to a guest cart. Existing `addToCart`/`updateCartItemQuantity`/`removeFromCart`/`clearCart` call sites (product cards, customization dialog, cart page, header badge) should call the API and refresh from the returned `Cart`.
  - Product refs accept UUID or slug; canonicalize display data from the response (the server returns snapshot `items`, `warnings`, totals, `itemCount`, `currency`). Render unavailable lines (`isAvailable:false`, `unavailableReason`) as non-selectable with remove action and show `warnings`. Cap is 50 distinct lines; merged identical configurations cap quantity at 20.
- [ ] **`client-ui/src/app/cart/page.tsx`, `cart-item-row.tsx`, `cart-hero.tsx`, header/mobile badge:** render server cart; quantity stepper calls PATCH (optimistic UI optional, reconcile with response); remove calls DELETE; clear calls DELETE `/cart`; empty cart state when no items. Cart responses are `Cache-Control: no-store`.
- [ ] **`client-ui/src/app/cart/components/order-summary.tsx`:** remove hardcoded `DELIVERY_FEE = 49`, `"In 45 mins"`, and any static free-delivery copy. Display server fields: `subtotalPaise`, `deliveryFeePaise` (show "Free" when 0), `discountPaise` (0 until coupons ship), `taxPaise`, `totalPaise`, `freeDeliveryThresholdPaise`/`amountToFreeDeliveryPaise` ("Add ₹X more for free delivery"), `minOrderPaise`/`amountToMinOrderPaise` (below-minimum shortfall), and `estimatedDeliveryMinutes`. Disable checkout while below minimum, restaurant not accepting orders, or cart has unavailable lines. Proceed to Checkout requires login; signed-out users are sent to `/login` (no guest checkout).
- [ ] **Pre-login price previews / product dialog:** if needed, call public `POST /api/v1/pricing/quote` (`{items:[...]}`) to show authoritative cart/preview totals; quotes accept 1–50 items, 1–20 quantity, enforce pizza size+crust and topping rules, ignore `couponCode`/`address`. `quote` never creates a cart or order.

### 2.6 Checkout and mock payment

- [ ] **Checkout is signed-in only** and requires a delivery address: call `POST /api/v1/orders` with one of `addressId` (owned saved address) or inline `deliveryAddress`, `paymentMethod:"online"` (COD is not supported), `items` (same shape as quote/cart lines), optional `specialInstructions` (≤ 500), optional `couponCode` (accepted and **ignored** — coupons are deferred). Send an `Idempotency-Key` per checkout attempt (UUID) so retries replay the same order/payment for 24h. Success returns `201 {data:{order, payment}}` with the order in `pending_payment`; map `409 PRODUCT_UNAVAILABLE` (refresh cart), `422 MIN_ORDER_NOT_MET` / `DELIVERY_AREA_NOT_SERVICEABLE`, and `503 SERVICE_UNAVAILABLE` (restaurant closed/schedule).
- [ ] **Mock payment flow (all orders paid upfront):** create/retry the intent with `POST /api/v1/orders/:idOrNumber/payments` (`{provider:"mock"}`, optional `Idempotency-Key` → `{paymentId, provider, providerOrderId, amountPaise, currency, publicKeyId}`), then confirm with `POST /api/v1/orders/:idOrNumber/payments/verify` (`{providerOrderId, providerPaymentId, signature}`; for mock, example `providerPaymentId: "mock_pay_<uuid>"`, `signature: "mock"`). Success returns `{order, payment}` with order `placed`/`paid`. Also support `GET /api/v1/orders/:idOrNumber/payments` (attempt history) and retry after a failed attempt. Do not show "order confirmed/placed" until verification succeeds (or the customer refreshes and sees `placed`). No real gateway UI is required in MVP.
- [ ] **No guest checkout, no COD, no cart merge, no uploading payment proofs.**

### 2.7 Orders, tracking and history

- [ ] **`client-ui/src/data/orders.ts` → API orders.** Replace `currentOrder`/`orderHistory` fixtures with:
  - `GET /api/v1/orders/active` → `{data: Order | null}` for the active order card (`order-tracking-card.tsx`). Keep `pending_payment` actionable (pay now / cancel).
  - `GET /api/v1/orders?status=all|active|<status>&page=&limit=` → `OrderListResponse` (`OrderSummary[]` + `meta`) for `order-history.tsx` (paginate; newest first). `itemsPreview`, `extraCount`, `itemCount`, `totalPaise`, `status`, `paymentStatus`, `placedAt`, `deliveredAt`, `primaryImageUrl`.
  - `GET /api/v1/orders/:idOrNumber` → full `Order` for detail; `GET /api/v1/orders/:idOrNumber/tracking` → `Tracking` (`statusLabel`, `estimatedDeliveryAt`, `steps[{key,label,state,completedAt}]`, `history`) for the timeline card. Confirm `:idOrNumber` accepts the order UUID or `PZYYYYMMDD-NNN`.
  - `POST /api/v1/orders/:idOrNumber/cancel` with optional `{reason}` (allowed only in `pending_payment`, `placed`, `confirmed`; paid cancellation triggers an immediate full mock refund) — show `422 INVALID_STATE` message when refused.
  - `POST /api/v1/orders/:idOrNumber/reorder` → returns a server `Cart`; toast/report skipped `warnings` (`PRODUCT_UNAVAILABLE`, `TOPPING_UNAVAILABLE`, `OPTION_UNAVAILABLE`) and navigate to cart on success; `409` when nothing is available or the 50-line cap would be exceeded.
- [ ] **Remove guest tracking:** `GET /orders/:idOrNumber/tracking` is owner-only and every `/orders*` route requires auth. Gate `/orders` and account pages behind login (redirect to `/login` when unauthenticated) and remove any mock/public tracking lookup. Use `statusLabel`/`steps` from the API rather than hardcoded step labels; cancelled orders show no active step.
- [ ] **Order history item counts/prices/images:** render from API snapshots (`imageUrl`/`primaryImageUrl`, formatted paise, `itemsPreview`), not from `menu.ts`.

### 2.8 Contact, footer, about, and remaining static data

- [ ] **Contact form** → `POST /api/v1/contact` (see §2.2).
- [ ] **Footer/about/header copy and info** → `/site/config` (see §2.2); align the stale contact-page schedule copy with D24 and the footer schedule.
- [ ] **Static images/media:** keep existing `client-ui/public` paths and API-provided URLs; no client image upload, no admin content upload endpoint.
- [ ] **Cleanup follow-up:** once nothing imports them, delete `client-ui/src/data/menu.ts` and `client-ui/src/data/orders.ts` (and the `localStorage` cart helper `client-ui/src/lib/cart.ts` if replaced). `backend/seeds/catalog.json` remains the server seed snapshot; it is not a frontend source of truth.

## 3. Suggested wiring order (follow-up PRs)

1. **Catalog reads:** site config + menu/categories/products/detail/popular/recommendations + product customization; delete `menu.ts` imports.
2. **Auth:** login/register + OTP verification with resend cooldown, session restore, logout, route guards.
3. **Cart + checkout:** server cart, server-calculated `OrderSummary`/free-delivery display, login-gated checkout, mock payment intent + verify.
4. **Orders:** active order, history with pagination, tracking timeline, cancel/reorder; remove `orders.ts` fixtures and guest tracking.
5. **Profile/addresses/settings:** user profile/preferences, preset avatars, address CRUD/default, sessions, password change, account deletion.
6. **Contact/footer/about:** `POST /contact`, `/site/config`-driven info and D24 hours; cleanup legacy static data.

## 4. API rules the UI must respect

- **Auth:** Bearer access token (memory) + HttpOnly rotating refresh cookie; refresh once on 401 via `POST /api/v1/auth/refresh`. Unverified login returns `403 EMAIL_NOT_VERIFIED`; registration never issues a session.
- **Orders:** login required; no guest cart/checkout/merge/tracking; Delhi-only addresses (`state` Delhi/New Delhi, PIN `110xxx`); online payment only (`paymentMethod:"online"`, no COD); mock capture required before order status `placed`; `PZYYYYMMDD-NNN` numbered per `Asia/Kolkata` day; paid cancellation is allowed only before preparation starts and refunds immediately; admin only sees paid orders.
- **Pricing:** integer paise; server authoritative; `POST /pricing/quote` and every cart response re-price live; unavailable lines stay visible with warnings but are excluded from totals; below-minimum is reported as shortfall (`200` quote, `422 MIN_ORDER_NOT_MET` at checkout).
- **Caching/headers:** public catalog/site config responses have `ETag` + public cache headers (`304` on `If-None-Match`); authenticated responses are `Cache-Control: no-store`.
- **Contact:** subject must be one of the five canonical labels (case-insensitive), rate-limited 5/min/IP, best-effort acknowledgement email; no file attachments.
- **Pagination/envelopes:** `{data, meta:{page,limit,total,totalPages}}` for paged lists, `{data, meta:{count}}` for simple lists, `{data}` for single resources; errors `{error:{code,message,details?,requestId?}}`.

## 5. Verification and out of scope

- Check the scaffold with `cd client-ui && npx tsc --noEmit` (already passing) and `npm run lint` / `npm run build` after wiring changes.
- Backend end-to-end verification uses `go run ./cmd/smoke` against a seeded API (see [`deployment.md`](deployment.md) §5): probes, site config, catalog, quote, admin login/dashboard/orders read, seeded smoke customer login, cart add, Delhi checkout, mock intent + verify, and tracking/detail confirming `placed`. No browser UI verification exists for M12 because pages were not rewired (D94).
- **Deferred / not in this handoff:** coupons (accepted but ignored in quote/checkout), admin UI (admin endpoints exist in the contract only), reviews, multi-restaurant support, social OAuth (T12.7 optional; route documented but unimplemented), real payment gateway/COD, and any image/file uploads.
