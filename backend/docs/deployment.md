# Deployment & Operations Runbook

Provider-agnostic operations guide for the Pizzaiolo Go API (plan.md T12.3/T12.4, decisions D87–D95). The same artifact (a single static binary or the Docker image) runs on Railway, Render, Fly.io or any VPS with a managed PostgreSQL 16 instance. Everything below is manual by design: CI builds and tests, but there is **no registry push and no deploy job** (D91).

For every environment variable, see [`.env.example`](../.env.example). The API validates all values at startup and fails fast with a combined list of problems from `internal/config`.

## 1. Architecture overview

| Component | Requirement | Notes |
| --- | --- | --- |
| API | This repository, `backend/` | Go 1.25 static binary (multi-stage `Dockerfile`, non-root `app` user), listens on `PORT` (default `8080`) |
| PostgreSQL | 16 (managed or self-hosted) | Required. `/readyz` checks DB connectivity **and** migration state |
| Redis | 7 (managed or self-hosted) | Required config (`REDIS_URL`), but **fail-open** for rate limiting: if Redis is down, requests are allowed and an error is logged (D20/D89) |
| Email | Resend API or SMTP | Required in production (`EMAIL_DRIVER=resend|smtp`); `log` is a metadata-only dev sink |
| Payments | Mock provider (`PAYMENT_PROVIDER=mock`) | Only provider in MVP (D60/D64); real gateways are deferred |
| Frontend | Next.js app in `client-ui/` (Vercel) | Set `NEXT_PUBLIC_API_URL` to this API; see [`frontend-wiring.md`](frontend-wiring.md) |

Non-API routes:

- `GET /healthz` — liveness probe, returns `200 {"status":"ok"}`.
- `GET /readyz` — readiness probe; `200 {"status":"ready","db":"up"}` only when PostgreSQL is reachable and migrations are up to date, otherwise `503` with `{"status":"not_ready","db":"down"|"up","migrations":...}`. Redis is deliberately not checked (D89).
- `GET /docs`, `GET /redoc`, `GET /docs/openapi.yaml`, `GET /docs/assets/:file` — unauthenticated interactive docs served from the embedded OpenAPI contract with self-contained assets (no CDN). Registered **only when `APP_ENV != production`**; production returns the standard `404` envelope (D87).
- `GET /metrics` — Prometheus text metrics, registered **only when `METRICS_ENABLED=true`** (default `false`), optional bearer token via `METRICS_TOKEN` (D88). No pprof routes exist. `/docs`, `/redoc` and `/metrics` are intentionally not in `openapi.yaml` (D95).

## 2. Environment variables

Copy from [`backend/.env.example`](../.env.example); never commit real values. Production values belong in the platform secret store (Railway/Render/Fly secrets, systemd `EnvironmentFile` with `0600`, etc.).

### Required at startup

| Variable | Notes |
| --- | --- |
| `APP_ENV` | `development` \| `staging` \| `production`. Only `production` enables HSTS and disables docs; `AUTO_MIGRATE=true` and `SMOKE_EMAIL`/`SMOKE_PASSWORD` are refused when `APP_ENV=production`. |
| `DATABASE_URL` | `postgres://user:pass@host:5432/db?sslmode=require` (managed providers usually require `sslmode=require`). |
| `REDIS_URL` | `redis://[:password@]host:6379/0` or `rediss://...` for TLS. |
| `JWT_SECRET` | ≥ 32 chars, random (`openssl rand -base64 48`). Must not contain `change-me` in production. |
| `MOCK_WEBHOOK_SECRET` | ≥ 16 chars, random. Used for HMAC-SHA256 `X-Webhook-Signature` on the mock webhook. Must not contain `change-me` in production. |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | Bootstrap admin used by `cmd/seed`; password ≥ 8 chars, non-placeholder in production. |
| `PROXY`/`PORT` | `PORT` defaults to `8080`; most PaaS providers inject `PORT`. |

### Production invariants enforced by `internal/config`

Startup fails unless all of these hold when `APP_ENV=production`:

- `SITE_URL` uses `https://` and `CORS_ALLOWED_ORIGINS` contains only exact `https://` origins (no `*`, no paths/trailing slashes).
- `COOKIE_SECURE=true`; `COOKIE_SAME_SITE=none` requires `COOKIE_SECURE=true`.
- `EMAIL_DRIVER=resend` with `RESEND_API_KEY`, or `EMAIL_DRIVER=smtp` with `SMTP_HOST` (`log` is rejected in production).
- `AUTO_MIGRATE=false`, `SEED_DEMO_DATA=false`, `SMOKE_EMAIL`/`SMOKE_PASSWORD` unset.
- `JWT_SECRET`, `MOCK_WEBHOOK_SECRET`, `ADMIN_PASSWORD` are not development placeholders.
- `PAYMENT_PROVIDER=mock` (the only supported value).

### Optional tuning

- **HTTP:** `HTTP_READ_TIMEOUT` (10s), `HTTP_WRITE_TIMEOUT` (20s, also the per-request handler timeout), `HTTP_IDLE_TIMEOUT` (60s), `HTTP_MAX_BODY_BYTES` (6291456). Read-header timeout is fixed at 5s.
- **Database pool:** `DB_MAX_CONNS` (10), `DB_MIN_CONNS` (1), `DB_CONN_MAX_LIFETIME` (30m). Size `DB_MAX_CONNS` × number of API replicas below the managed PostgreSQL connection limit.
- **Slow queries:** `DB_SLOW_QUERY_MS` (500; `0` disables). Queries slower than this log a `WARN` with normalized statement + duration only — never bind args (D89).
- **Cookies/CORS/proxies:** `COOKIE_DOMAIN` (empty = host-only cookie), `COOKIE_SAME_SITE` (`lax` local; `none` when frontend and API are on different sites), `CORS_ALLOWED_ORIGINS`, `TRUSTED_PROXIES` (comma-separated IPs/CIDRs of your reverse proxy/load balancer used for client IP extraction; leave empty behind an unknown proxy to use the direct peer).
- **Metrics:** `METRICS_ENABLED` (false), `METRICS_TOKEN` (if set, `GET /metrics` requires `Authorization: Bearer <token>`).
- **Rate limits:** `RATE_LIMIT_ENABLED` and the `RATE_LIMIT_*` values documented in `.env.example`. Redis failures fail open.
- **Scheduling:** `SCHEDULE_ENFORCEMENT` (false) blocks checkout outside opening hours with `503`.
- **Logging:** `LOG_LEVEL` (`info` recommended in production), `GIN_MODE=release`.

## 3. Manual deploy runbook

### 3.1 Provision infrastructure

1. Create a managed PostgreSQL 16 database. Copy its TLS connection string into `DATABASE_URL` (append `?sslmode=require` if the provider does not include it). Take a baseline backup/snapshot before first deploy.
2. Create a managed Redis 7 instance (TLS `rediss://` if offered). Put the URL in `REDIS_URL`.
3. Create the API service from this repository. Build options:
   - **Docker:** build context `backend/`, Dockerfile `backend/Dockerfile` (Go 1.25 build stage → non-root `alpine:3.21` runtime with `HEALTHCHECK` on `http://127.0.0.1:8080/healthz`). Start command is the image `ENTRYPOINT` (`/usr/local/bin/api`).
   - **Buildpack/binary:** `go build -trimpath -ldflags="-s -w" -o bin/api ./cmd/api` with `backend/` as the working directory, then run `./bin/api`.
4. Set the secret environment variables from §2. Set `APP_ENV=production` only on the production service.

### 3.2 HTTPS, cookies and CORS

- Terminate TLS at the platform load balancer / reverse proxy and forward `X-Forwarded-Proto: https` and `X-Forwarded-For` to the API. Do not expose the container port directly over plain HTTP publicly.
- Set `SITE_URL=https://<frontend-domain>` (used for links in emails).
- Set `CORS_ALLOWED_ORIGINS` to the **exact** frontend origins, comma-separated, no trailing slash:
  - Production Vercel domain(s), e.g. `https://pizzaiolo.example.com`.
  - Add Vercel preview domains explicitly only if needed (e.g. `https://pizzaiolo-git-main-team.vercel.app`); wildcards and regex are rejected at startup. Preview URLs rotate, so prefer a stable branch alias or a custom preview domain (D90).
  - For cross-site frontend/API deployments (Vercel frontend → API on another origin), set `COOKIE_SAME_SITE=none` and `COOKIE_SECURE=true` so the refresh-token cookie is sent on credentialed requests. If the API is served on the same site (e.g. `api.example.com` and `www.example.com` with `COOKIE_DOMAIN=.example.com`), `lax` can work locally but `none` is the usual cross-origin choice.
- Behind a proxy/load balancer, set `TRUSTED_PROXIES` to its egress IP/CIDR(s) so rate limiting keys on the real client IP rather than the proxy address.
- In production, every response gets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Strict-Transport-Security`, and the API CSP `default-src 'none'; frame-ancestors 'none'`.

### 3.3 Migrations and seed (before starting the API)

The API container uses `AUTO_MIGRATE=false` outside development; run migrations explicitly. Both CLIs read the process environment (`DATABASE_URL`; `APP_ENV` must be non-development or omitted so no local `.env` is loaded—set `DATABASE_URL` explicitly in the job environment).

```bash
cd backend
go run ./cmd/migrate up        # idempotent; applies embedded migrations
go run ./cmd/migrate version   # prints "version: N dirty: false"
go run ./cmd/seed              # idempotent catalog/restaurant/settings/admin seed
```

- `cmd/migrate` only needs `DATABASE_URL` (it does not need full server config).
- `cmd/seed` loads the full validated config (it reuses `internal/config`), so supply the same required variables as the API. It upserts the catalog from `seeds/catalog.json` by slug in one transaction, seeds the restaurant settings/opening hours, and creates the `ADMIN_EMAIL` admin only if that email does not exist.
- `cmd/seed` is safe to re-run; existing rows are updated in place without changing IDs.
- **Smoke customer (non-production only):** setting both `SMOKE_EMAIL` and `SMOKE_PASSWORD` makes `cmd/seed` create/update a verified `customer` with those credentials for `cmd/smoke`. Setting either in `APP_ENV=production` is refused by config validation (D93). Seed it on staging, not production.
- `SEED_DEMO_DATA=true` is non-production only and refused in production.
- If you deploy as an immutable image, run migrations with the same image/tag or from a CI release step before rolling the API.

Verify readiness after deploying:

```bash
curl -fsS https://<api-domain>/healthz
curl -fsS https://<api-domain>/readyz
```

`/readyz` returning `503` with `migrations` not up to date means the migration step was skipped or failed.

### 3.4 Mock payments webhook

The mock provider is the only payment gateway in MVP. Configure your external mock/automation (or leave unset; the customer `/verify` flow alone places orders):

- URL: `POST https://<api-domain>/api/v1/payments/webhook/mock`
- Header: `X-Webhook-Signature: <lowercase hex HMAC-SHA256 over the exact raw request body using MOCK_WEBHOOK_SECRET>`
- Event types: `payment.captured`, `payment.failed`, `refund.processed`.
- The endpoint is public (no bearer token) but rejects bad signatures and malformed payloads with `400`. Duplicate/unknown events return `200 {"received": true}` without writes.

Rotate `MOCK_WEBHOOK_SECRET` only together with the sender configuration; changing it invalidates signatures from in-flight senders.

### 3.5 Monitoring and logs

- **Logs:** structured JSON via `slog` with request IDs. `Authorization`/`Cookie` headers, request bodies, tokens, passwords, OTPs, emails and phone numbers are redacted/omitted (D89). Slow DB queries log a `WARN` with normalized statement + duration only, never bind values.
- **Metrics:** set `METRICS_ENABLED=true` and a strong `METRICS_TOKEN`; scrape `GET https://<api-domain>/metrics` with `Authorization: Bearer <token>`. Exposes `pizzaiolo_http_requests_total{method,route,status}`, `pizzaiolo_http_requests_in_flight`, `pizzaiolo_process_start_time_seconds`, `pizzaiolo_go_goroutines`, `pizzaiolo_go_mem_heap_alloc_bytes`, `pizzaiolo_go_mem_heap_sys_bytes`. Restrict `/metrics` at the proxy if possible; no pprof is exposed.
- **Probes:** use `GET /healthz` for liveness and `GET /readyz` for readiness (DB + migrations). Do not use `/readyz` for liveness: a DB blip should remove the pod from rotation, not restart it.
- **Requests/timeouts:** platform/gateway timeout should exceed `HTTP_WRITE_TIMEOUT` (20s default). Shutdown drains in-flight requests for up to 10s after `SIGTERM` (`cmd/api` graceful shutdown), so give the platform a termination grace period > 10s.

## 4. Running the container locally

```bash
cd backend
cp .env.example .env    # edit values; put host Postgres on host.docker.internal if needed
docker compose up -d redis
docker compose --profile api up -d --build
# or standalone:
docker build -t pizzaiolo-api .
docker run --rm --env-file .env -p 8080:8080 pizzaiolo-api
```

- The compose `api` service sets `APP_ENV=development`, `AUTO_MIGRATE=false`, and overrides `DATABASE_URL`/`REDIS_URL` via `API_DATABASE_URL`/`API_REDIS_URL` (defaults: Postgres on `host.docker.internal`, Redis at the compose service `redis`).
- The runtime container runs as non-root user `app` and health-checks `/healthz` with `wget`.
- CI builds the image (`docker build -t pizzaiolo-api ./backend`) to catch Dockerfile breakage; it does not push or deploy.

## 5. Post-deploy smoke test (`cmd/smoke`)

`go run ./cmd/smoke` verifies a running API end-to-end (D93). It does **not** require full server config, only the smoke variables. In development it reads a local `.env`; in staging/production run it from a shell/secret store that exports the variables (`APP_ENV` non-development skips `.env` loading).

Required environment:

| Variable | Purpose |
| --- | --- |
| `SMOKE_BASE_URL` | API base URL, default `http://localhost:8080` |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | Admin account for login, dashboard stats and admin orders read |
| `SMOKE_EMAIL` / `SMOKE_PASSWORD` | Verified customer created by `cmd/seed` (must have been seeded with those values) |

Run:

```bash
cd backend
go run ./cmd/smoke
```

Checks performed (stops at the first failure, 17 checks on success):

1. `GET /healthz` and `GET /readyz`.
2. `GET /api/v1/site/config` (currency INR, restaurant name, accepting orders).
3. `GET /api/v1/menu/products` and a product detail (`GET /api/v1/menu/products/:slug`, preferring an available pizza).
4. `POST /api/v1/pricing/quote` for that product.
5. Admin `POST /api/v1/auth/login`, then `GET /api/v1/admin/dashboard/stats?range=today` and `GET /api/v1/admin/orders?page=1&limit=1`.
6. Smoke customer `POST /api/v1/auth/login`, clears the cart (`DELETE /api/v1/cart`), adds the item (`POST /api/v1/cart/items`).
7. Checkout `POST /api/v1/orders` with an inline Delhi address and a per-run `Idempotency-Key` (order must be `pending_payment`).
8. Mock intent `POST /api/v1/orders/:id/payments` with an `Idempotency-Key`.
9. Verify `POST /api/v1/orders/:id/payments/verify` (order must be `placed`/`paid`).
10. `GET /api/v1/orders/:id/tracking` and `GET /api/v1/orders/:id` confirm `placed`.

Notes:

- The smoke test leaves a real paid `placed` order in the target database and an item in the smoke customer's cart (the next run clears the cart first). Run it against staging, not the production customer database.
- There is **no OTP bypass endpoint**: the smoke customer is seeded as already verified; do not attempt to bypass email verification.
- Passwords, emails, and access tokens are redacted from all output and error messages (`[REDACTED]`).
- The smoke run requires the restaurant to be accepting orders and not blocked by `SCHEDULE_ENFORCEMENT` if enabled.

## 6. Backup and restore

### PostgreSQL (source of truth)

- Enable the provider's automated daily backups and point-in-time recovery (PITR) for production; keep at least 7 days. Take a manual snapshot before migrations and before deploying a release with schema changes.
- **Manual logical backup:**

  ```bash
  pg_dump "$DATABASE_URL" --format=custom --no-owner --file=pizzaiolo-$(date +%F).dump
  ```

- **Restore into a fresh database:**

  ```bash
  createdb -h <host> -U <user> pizzaiolo_restore
  pg_restore --clean --if-exists --no-owner --dbname="$RESTORE_DATABASE_URL" pizzaiolo-$(date +%F).dump
  ```

  Then point the API at the restored database, run `go run ./cmd/migrate up` (to confirm schema version), and check `/readyz` and `/healthz`.
- Never restore over the live production database while the API is running; stop/scale the API to zero during a restore.
- Test restore at least once per quarter into a throwaway database.

### Redis

Redis holds only rate-limit counters and ephemeral cache state; it is **not** a source of truth and can be recreated empty with no data loss. No backup is required. Restarting Redis only resets rate-limit windows.

### Secrets

Back up secret values in the team password manager, not in the repository. Losing `JWT_SECRET` invalidates all access tokens (users re-login) but does not lose data; rotating `MOCK_WEBHOOK_SECRET` requires updating webhook senders; rotating `ADMIN_PASSWORD` in the secret store does **not** change an existing admin's password in the database (the seed only creates a missing admin) — change it via the app or a deliberate DB/admin flow.

## 7. Rollback

1. **Application rollback (preferred):** redeploy the previous image tag/release. Additive migrations in this project are generally backward-compatible; if the previous release cannot run against the new schema, restore from the pre-deploy backup instead.
2. **Schema rollback:** migrations are embedded and reversible one step at a time:

   ```bash
   cd backend
   go run ./cmd/migrate version
   go run ./cmd/migrate down        # rolls back one migration
   go run ./cmd/migrate down all    # destructive; only for disposable environments
   ```

   Roll back with the API stopped or scaled to zero, and prefer `down <n>` over `down all` in production. After rollback, run `cmd/migrate version` and verify `/readyz`.
3. **Data rollback:** restore the pre-deploy PostgreSQL snapshot as in §6, then point the API at it. Any orders/payments created after the snapshot are lost — communicate to the team.
4. **Post-rollback verification:** run `/healthz` and `/readyz`, then the smoke test against the target (staging always; production only if you accept creating a paid order, or verify read probes manually).

## 8. Troubleshooting quick reference

| Symptom | Likely cause / fix |
| --- | --- |
| Process exits at startup with `invalid configuration: ...` | Missing/invalid env var; the message lists all problems. Check production invariants in §2. |
| `/readyz` returns `503`, `db: down` | Wrong `DATABASE_URL`, TLS/ssl mode, network/firewall, or PostgreSQL down. |
| `/readyz` returns `503`, `db: up`, `migrations` not current | Run `go run ./cmd/migrate up` and redeploy/restart. |
| Login/refresh fails with 401 on the frontend | Cross-site cookie blocked: check `COOKIE_SAME_SITE=none`, `COOKIE_SECURE=true`, exact `CORS_ALLOWED_ORIGINS`, `credentials: 'include'` on fetch. |
| Browser CORS error | Origin mismatch (scheme/host/port/trailing slash); only exact origins in `CORS_ALLOWED_ORIGINS` are allowed. |
| Rate limiting keys everyone to the proxy IP | Set `TRUSTED_PROXIES` to the proxy CIDR and ensure it sends `X-Forwarded-For`. |
| `/metrics` returns 404 | `METRICS_ENABLED=false`; set `true` and restart. `401` means `METRICS_TOKEN` mismatch. |
| `/docs` or `/redoc` returns 404 | Expected when `APP_ENV=production` (D87). |
| Emails not delivered | `EMAIL_DRIVER=log` (dev only), missing `RESEND_API_KEY`/SMTP creds, or provider rejection; delivery is best-effort async and failures are logged without failing requests. |
| `cmd/seed` refuses `SMOKE_*` | `APP_ENV=production` forbids smoke credentials; seed them only in local/staging. |
| Smoke customer login fails | Run `cmd/seed` on the target with matching `SMOKE_EMAIL`/`SMOKE_PASSWORD`, and ensure the user is verified. |
