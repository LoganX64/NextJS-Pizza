# 🍕 Pizzaiolo

> *Crafted with Passion, Baked with Tradition.*

An Italian heritage meets modern pizzeria web application built with **Next.js 15 (App Router)**, **React 19**, **TypeScript**, and **Tailwind CSS**, backed by a **Go + Gin + PostgreSQL** API in [`backend/`](backend/), specified by a validated OpenAPI 3.1 contract.

> **Project status:** the backend MVP (M0–M12) is implemented. The storefront in `client-ui/` is still the current static/local-storage UI; M12 delivered the frontend wiring guide, environment template and a type-checked API client scaffold ([`backend/docs/frontend-wiring.md`](backend/docs/frontend-wiring.md)), while full page rewiring is tracked as follow-up PRs after owner sign-off (D94).

---

## 🏗 Architecture

```text
┌─────────────────────────┐         HTTPS / JSON / Bearer + HttpOnly refresh cookie
│  Next.js storefront     │  ───────────────────────────────────────────────────────┐
│  client-ui/ (Vercel)    │  ◀───────────────────────────────────────────────────┐  │
└─────────────────────────┘        CORS exact origins, credentials: 'include'    │  │
                                                                                 │  ▼
                                                                    ┌──────────────────────────┐
                                                                    │ Go + Gin API (backend/)  │
                                                                    │ /api/v1 · /healthz       │
                                                                    │ /readyz · /docs (non-prod)│
                                                                    │ /metrics (opt-in)        │
                                                                    └───────┬──────────┬───────┘
                                                                            │          │
                                                            PostgreSQL 16   │          │   Redis 7 (rate limits,
                                                            (source of truth)│          │   fail-open)
                                                                            ▼          ▼
                                                      Resend/SMTP/log email · mock payment gateway only (MVP)
```

- **API:** REST JSON under `/api/v1` with `{data, meta}` envelopes and standard error envelopes; OpenAPI 3.1 contract is the source of truth (88 operations, 68 paths, 132 schemas).
- **Auth:** email + password, 6-digit email OTP verification, short-lived JWT access tokens, rotating HttpOnly refresh-token cookie sessions, RBAC (`customer`/`admin`), Redis-backed rate limits.
- **Domain:** public catalog with ETag caching, server-authoritative paise pricing, authenticated server cart, login-required checkout (no guest cart/checkout/tracking), Delhi-only delivery, upfront mock payments (`pending_payment` → `placed`), tracking, cancel/reorder, refunds, contact inbox, notifications, admin operations and catalog/settings APIs.
- **Ops:** structured redacted logs with request IDs and slow-query warnings, `/healthz` + `/readyz`, optional token-gated `/metrics`, graceful shutdown, multi-stage non-root Docker image, CI with OpenAPI lint/drift, `govulncheck`, race tests and Docker build, weekly Dependabot.

---

## 🚀 Frontend Features (current `client-ui/`)

- **Video Hero Section**: Framed background video with responsive desktop/mobile MP4 sources, poster fallback, and `prefers-reduced-motion` support
- **Popular Items Spotlight**: Curated top picks with `All`, `Veg`, and `Non-Veg` filter tabs
- **Full Menu Tabs**: Browse menu categories with dietary badges (currently static `menu.ts` data until wired to the API)
- **Pizza Customization Dialog**: Choose size, crust, and extra toppings with live price calculation
- **Cart (`/cart`)**: `localStorage`-backed cart with live item count badge, quantity steppers, item removal, and clear-cart actions (to be replaced by the authenticated server cart)
- **Account, orders, contact pages**: UI shells backed by static fixtures today; see the wiring checklist
- **Responsive Navigation**: Desktop header with restaurant selector and cart badge, plus a mobile bottom navigation bar
- **Vercel Web Analytics**: Integrated via `@vercel/analytics/next` in the root layout

---

## 🛠 Tech Stack

| Layer | Technology |
| --- | --- |
| Frontend framework | Next.js 15.0.8 (App Router), React 19.1.10, Tailwind CSS, Radix UI, TypeScript 5 |
| Frontend state | React Hooks + `localStorage` (`pizza-cart`, current static UI) |
| Hosting / analytics | Vercel Web Analytics (`@vercel/analytics`), Vercel |
| Backend | Go 1.25, Gin, PostgreSQL 16 (`pgx/v5`, `sqlc`, `golang-migrate`), Redis 7 |
| API contract | OpenAPI 3.1 — 88 operations, 68 paths, 132 schemas |
| Payments | Mock provider only in MVP (no COD); all orders paid upfront |
| Delivery | Delhi-only serviceable addresses (`state` Delhi/New Delhi, PIN `110xxx`) |
| Email | `log` sink in dev/test; Resend or SMTP in production |
| Containers / CI | Multi-stage non-root Docker image, GitHub Actions (`backend-ci.yml`), Docker Compose dev profile |

---

## 📂 Project Structure

```text
NextJS-Pizza/
├── README.md                       # This file
├── plan.md                         # Architecture, schema, endpoint catalog, phases & decisions
├── tracker.md                      # Phase progress and verification log
├── .github/
│   ├── workflows/backend-ci.yml    # vet, race tests, build, Docker build, OpenAPI lint/drift, govulncheck
│   └── dependabot.yml              # Weekly gomod + github-actions updates
├── backend/                        # Go + Gin + PostgreSQL API
│   ├── README.md                   # Backend setup, tooling, API conventions, module status
│   ├── .env.example                # Every backend environment variable
│   ├── Dockerfile                  # Multi-stage, non-root runtime + healthcheck
│   ├── docker-compose.yml          # redis (dev); optional api profile
│   ├── cmd/                        # api, migrate, seed, smoke
│   ├── internal/                   # domain packages, httpserver (docs.go, metrics.go), smoke runner
│   ├── migrations/ queries/ db/    # schema, sqlc queries + generated code
│   ├── seeds/catalog.json          # Menu snapshot (seeded into PostgreSQL)
│   ├── scripts/export-menu.mjs     # Re-export catalog snapshot from menu.ts
│   ├── tests/                      # Integration suites incl. M12 authorization matrix
│   └── docs/
│       ├── openapi.yaml            # OpenAPI 3.1 contract (source of truth)
│       ├── decisions.md            # Decision log D1–D95
│       ├── API_CHANGELOG.md        # Contract versioning + changelog
│       ├── deployment.md           # Deploy, ops, backup/restore, rollback, smoke runbook
│       ├── frontend-wiring.md      # Storefront → API mapping checklist + handoff
│       ├── redocly.yaml            # Lint config
│       └── assets/                 # Self-contained Swagger UI / ReDoc assets (embedded, no CDN)
└── client-ui/                      # Next.js application root (Vercel Root Directory)
    ├── .env.example                # NEXT_PUBLIC_API_URL
    ├── public/                     # Static pizza/beverage images, hero videos, avatars
    └── src/
        ├── app/                    # (home), cart, orders, profile, login, contact, about pages
        ├── components/             # custom + Radix UI primitives
        ├── data/                   # Static menu.ts / orders.ts fixtures (to be removed after wiring)
        ├── hooks/                  # useCartCount
        └── lib/
            ├── api/                # Typed API client scaffold (fetch wrapper, refresh, types, endpoints)
            └── cart.ts, site.ts, utils.ts
```

---

## ⚙️ Local Setup

### Prerequisites

- **Backend:** Go 1.25, PostgreSQL 16, Docker (for Redis) — exact database setup and commands live in [`backend/README.md`](backend/README.md)
- **Frontend:** Node.js + npm or pnpm

### 1. Run the backend

```bash
cd backend
cp .env.example .env              # edit secrets/admin/smoke values as needed
docker compose up -d redis        # Redis for rate limiting
go run ./cmd/migrate up           # apply embedded migrations
go run ./cmd/seed                 # idempotent catalog/restaurant/admin seed
go run ./cmd/api                  # http://localhost:8080
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
```

- Interactive docs (development/staging only): <http://localhost:8080/docs> and <http://localhost:8080/redoc>.
- Production runbook (managed Postgres/Redis, secrets, HTTPS/cookies, CORS, webhooks, backup/restore, rollback, Docker): [`backend/docs/deployment.md`](backend/docs/deployment.md).
- Post-deploy smoke test: `cd backend && go run ./cmd/smoke` (checks health/readiness, catalog, quote, admin reads, and a full mock-paid order for the seeded smoke customer; see `SMOKE_BASE_URL`, `SMOKE_EMAIL`, `SMOKE_PASSWORD` in `backend/.env.example`).
- Tests: `go test ./...`; integration tests require `TEST_DATABASE_URL` (database name ending in `_test`) and `TEST_REDIS_URL` (Redis DB index > 0). CI also runs race tests, OpenAPI lint/drift, `govulncheck` and a Docker build.

### 2. Run the frontend

```bash
cd client-ui
cp .env.example .env.local        # NEXT_PUBLIC_API_URL=http://localhost:8080
pnpm install                      # or npm install
pnpm dev                          # http://localhost:3000
```

Lint & production build:

```bash
pnpm lint
pnpm build
```

The typed API scaffold type-checks with `npx tsc --noEmit`; see [`backend/docs/frontend-wiring.md`](backend/docs/frontend-wiring.md) before wiring pages.

---

## 🔐 Environment Variables

| File | Purpose |
| --- | --- |
| [`backend/.env.example`](backend/.env.example) | Every backend variable: `APP_ENV`, `DATABASE_URL`, `REDIS_URL`, `JWT_SECRET`, `MOCK_WEBHOOK_SECRET`, `ADMIN_*`, `SMOKE_*`, email/SMTP/Resend, CORS/trusted proxies, cookie flags, rate limits, timeouts/pool/slow-query, metrics (`METRICS_ENABLED`, `METRICS_TOKEN`), `NEXT_PUBLIC...` is frontend-only. Production invariants are validated at startup (see [`deployment.md`](backend/docs/deployment.md) §2). |
| [`client-ui/.env.example`](client-ui/.env.example) | `NEXT_PUBLIC_API_URL` — base URL of the API (default `http://localhost:8080`). |

---

## 📡 Endpoints & API Documentation

- **Contract (source of truth):** [`backend/docs/openapi.yaml`](backend/docs/openapi.yaml) — 88 operations, 68 paths, 132 schemas. Validate with:

  ```bash
  npx --yes @redocly/cli@latest lint backend/docs/openapi.yaml --config backend/docs/redocly.yaml
  ```

- **Interactive docs (non-production):** `GET /docs` (Swagger UI, embedded assets, no CDN), `GET /redoc`, `GET /docs/openapi.yaml`, `GET /docs/assets/:file`. Production returns `404`.
- **Ops routes outside OpenAPI:** `GET /healthz`, `GET /readyz`, `GET /metrics` (only with `METRICS_ENABLED=true`; optional bearer `METRICS_TOKEN`), plus non-prod docs routes.
- **Conventions:** business routes under `/api/v1`; JSON `{data, meta}` envelopes; error envelope `{error:{code,message,details?,requestId?}}`; money in integer paise; ISO-8601 UTC timestamps; bearer access token + HttpOnly refresh cookie; pagination `page`/`limit` with `meta`.
- **Docs:** [Backend README](backend/README.md) · [Deployment runbook](backend/docs/deployment.md) · [Frontend wiring guide](backend/docs/frontend-wiring.md) · [Decision log](backend/docs/decisions.md) · [API changelog](backend/docs/API_CHANGELOG.md) · [Plan](plan.md)

---

## 📊 Module Status

| Module | Scope | Status |
| --- | --- | --- |
| M0 | Contracts & decisions | ✅ Complete — OpenAPI 88/68/132, decisions D1–D95 |
| M1 | Core platform | ✅ Complete — config, middleware, DB/Redis, migrations, probes |
| M2 | Data layer | ✅ Complete — 6 migrations, sqlc, idempotent seed (26 products) |
| M3 | Identity | ✅ Complete — OTP email verification, sessions, password reset/change, RBAC |
| M4 | Customer account | ✅ Complete — profile/preferences, preset avatars, address book (Delhi-only) |
| M5 | Menu | ✅ Complete — public site config + catalog reads with ETag/304 |
| M6 | Cart & pricing | ✅ Complete — authoritative pricing engine, quote, authenticated cart |
| M7 | Orders | ✅ Complete — checkout/numbering/idempotency, history, tracking, cancel, reorder |
| M8 | Payments | ✅ Complete — mock gateway, intent/verify, signed webhooks, refunds |
| M9 | Communication | ✅ Complete — contact inbox/replies, Resend/SMTP/log notifier, async emails |
| M10 | Back office operations | ✅ Complete — dashboard, orders/status/refunds, customers, audit APIs |
| M11 | Back office content | ✅ Complete — admin catalog/products/toppings/options/settings/hours APIs; no uploads |
| M12 | Delivery | ✅ Code/docs complete — embedded docs, metrics, authz matrix, smoke CLI, CI hardening, deployment + frontend handoff; staging deploy/smoke run and remote CI/race verification pending |

---

## 🧩 Deferred Items (post-MVP)

- **Coupons/promotions:** `couponCode` is accepted and ignored in quote/checkout; `discountPaise` is reserved at 0; no coupon endpoints.
- **Admin UI:** admin endpoints and Swagger/ReDoc exist; a separate admin frontend is out of scope (D13).
- **Reviews/ratings:** not implemented.
- **Multi-restaurant:** single restaurant with one catalog/settings record.
- **Social OAuth (T12.7, optional):** `POST /api/v1/auth/oauth/{provider}` is documented in the contract but not implemented (404); UI keeps social login "coming soon".
- **Real payment gateways / COD:** mock provider only; every order is paid upfront online.
- **Uploads:** retired — no upload endpoints or storage drivers; image fields are static paths or external URLs only.
- **Storefront page wiring:** `client-ui/` pages/components remain on static/localStorage data; follow [`backend/docs/frontend-wiring.md`](backend/docs/frontend-wiring.md) in follow-up PRs, then remove `src/data/menu.ts`, `src/data/orders.ts` and the guest cart helper.

---

## ▲ Deploying on Vercel

- Set the Vercel **Root Directory** to `client-ui`.
- Vercel detects `pnpm-lock.yaml` and builds with `pnpm` automatically.
- Set `NEXT_PUBLIC_API_URL` to the deployed API origin, and configure the API's `CORS_ALLOWED_ORIGINS` with the exact Vercel origin(s) and cross-site cookie settings (`COOKIE_SECURE=true`, `COOKIE_SAME_SITE=none`) — see [`backend/docs/deployment.md`](backend/docs/deployment.md).
- Enable **Web Analytics** in the Vercel project dashboard under the **Analytics** tab to collect metrics from `<Analytics />`.

---

## 💡 Notes

- Current cart state is persisted client-side in `localStorage` (`pizza-cart`) with cross-tab synchronization; the wired version uses the authenticated server cart (no guest cart/merge) per the backend contract.
- Static media assets (pizza cutouts, beverage cutouts, and `/Video/hero/*`) are served from `client-ui/public`.
- Backend tests, contract validation commands and per-module details are documented in [`backend/README.md`](backend/README.md); phase history and verification notes are in [`tracker.md`](tracker.md).

---

## 📄 License

MIT License

---

## 👨‍💻 Author

**Jitin K**  
[GitHub](https://github.com/LoganX64)
