# 🍕 Pizzaiolo

> *Crafted with Passion, Baked with Tradition.*

An Italian heritage meets modern pizzeria web application built with **Next.js 15 (App Router)**, **React 19**, **TypeScript**, and **Tailwind CSS**, featuring a responsive video hero, popular picks, dietary filtering, customizable pizzas, persistent cart management, SEO metadata, and Vercel Web Analytics. A **Go + Gin + PostgreSQL** backend lives in [`backend/`](backend/), specified by a validated OpenAPI 3.1 contract.

---

## 🚀 Features

- **Video Hero Section**: Framed background video with responsive desktop/mobile MP4 sources, poster fallback, and `prefers-reduced-motion` support
- **Popular Items Spotlight**: Curated top picks with `All`, `Veg`, and `Non-Veg` filter tabs
- **Full Menu Tabs**: Browse `All`, `Veg`, `Non-Veg`, and `Beverages` (16 pizzas and 6 beverages) with dietary badges
- **Pizza Customization Dialog**: Choose size (`Small`, `Medium`, `Large`), crust (`Thin`, `Thick`), and extra toppings with live price calculation
- **Persistent Cart (`/cart`)**: `localStorage`-backed cart with live item count badge, quantity steppers, item removal, and clear-cart actions
- **Responsive Navigation**: Desktop header with restaurant selector and cart badge, plus a mobile bottom navigation bar with quick account/cart access
- **Vercel Web Analytics**: Integrated via `@vercel/analytics/next` in the root layout

---

## 🛠 Tech Stack

| Layer | Technology |
| --- | --- |
| Framework | Next.js 15.0.8 (App Router) |
| UI & Styling | React 19.1.10, Tailwind CSS, Radix UI |
| Language | TypeScript 5 |
| Icons | Lucide React |
| State & Storage | React Hooks + `localStorage` (`pizza-cart`) |
| Analytics & Hosting | Vercel Web Analytics (`@vercel/analytics`), Vercel |
| Backend | Go, Gin, PostgreSQL (`backend/`) |

---

## 📦 Dependencies (`client-ui/package.json`)

### Main dependencies

- `next` `15.0.8`
- `react` `19.1.10`, `react-dom` `19.1.10`
- `@vercel/analytics` `^2.0.1`
- `@radix-ui/*` (`react-dialog`, `react-label`, `react-radio-group`, `react-select`, `react-slot`, `react-tabs`)
- `lucide-react` `^0.456.0`
- `clsx`, `class-variance-authority`, `tailwind-merge`, `tailwindcss-animate`

### Dev dependencies

- `typescript` `^5`
- `eslint` `^8`, `eslint-config-next` `15.0.8`
- `@types/node`, `@types/react`, `@types/react-dom`
- `postcss`, `tailwindcss` `^3.4.1`

---

## 📂 Project Structure

```text
NextJS-Pizza/
├── README.md
├── plan.md                     # Project plan: architecture, schema, endpoint catalog, phases & decisions
├── backend/                    # Go + Gin + PostgreSQL API
│   ├── README.md               # Backend setup, tooling, API conventions
│   ├── .env.example            # Every environment variable
│   ├── seeds/catalog.json      # Menu snapshot exported from client-ui
│   ├── scripts/export-menu.mjs # Re-export catalog from menu.ts
│   └── docs/
│       ├── openapi.yaml        # OpenAPI 3.1 contract (source of truth)
│       ├── decisions.md        # Decision log
│       ├── API_CHANGELOG.md    # Contract versioning + changelog
│       └── redocly.yaml        # Lint config
└── client-ui/                  # Next.js application root (Vercel Root Directory)
    ├── public/                 # Static pizza/beverage images and hero videos
    └── src/
        ├── app/
        │   ├── (home)/         # Home page + PopularItems, ProductCard, customization dialog
        │   ├── cart/           # Dedicated cart page (/cart)
        │   ├── globals.css     # Tailwind & CSS theme variables
        │   └── layout.tsx      # Root layout (Header, Footer, MobileBottomNav, Analytics)
        ├── components/
        │   ├── custom/         # Header, Footer, Logo, DietaryBadge, MobileBottomNav, etc.
        │   └── ui/             # Radix-based UI primitives (Button, Card, Dialog, Tabs, etc.)
        ├── data/               # Menu catalog (menu.ts)
        ├── hooks/              # useCartCount hook
        └── lib/                # Cart persistence utilities (cart.ts) and helpers (utils.ts)
```

---

## ⚙️ Installation & Setup

### 1. Clone the repository

```bash
git clone https://github.com/LoganX64/NextJS-Pizza.git
cd NextJS-Pizza/client-ui
```

### 2. Install dependencies

```bash
pnpm install
# or
npm install
```

### 3. Run the development server

```bash
pnpm dev
# or
npm run dev
```

Open [http://localhost:3000](http://localhost:3000) to view the app.

### 4. Lint & production build

```bash
pnpm lint
pnpm build
```

---

## ⚙️ Backend (`backend/`)

The Go + Gin + PostgreSQL API lives in [`backend/`](backend/). It provides:

- **Accounts & auth** — email + password, 6-digit email OTP verification, JWT access tokens, rotating refresh cookie sessions, preset avatars, address book
- **Catalog & pricing** — categories, menu products, customization options, toppings, search/filter/sort, recommendations, server-authoritative quotes
- **Cart & orders** — authenticated server cart, checkout with order snapshots, status timeline, tracking, cancellation, reorder
- **Payments** — upfront payment through a `PaymentGateway` interface with a mock provider only in MVP (no COD), signed webhooks, refunds
- **Communication** — contact inbox/replies and transactional auth/order/refund emails (`log`, Resend or SMTP)
- **Admin API** — dashboard metrics, order/refund management, customer admin, catalog & settings management, audit logs

| Concern | Choice |
| --- | --- |
| Language / framework | Go 1.25+, Gin |
| Database | PostgreSQL 16, `pgx/v5`, `sqlc`, `golang-migrate` |
| API style | REST JSON under `/api/v1`, `{data, meta}` envelopes, page/limit pagination |
| OpenAPI | 3.1 contract — 88 operations, 68 paths, 132 schemas |
| Payments | Mock provider only in MVP; all orders paid upfront |
| Delivery | Delhi-only serviceable addresses |

### Backend documentation

- [Backend README](backend/README.md) — setup, tooling, layout, API conventions
- [OpenAPI contract](backend/docs/openapi.yaml) — source of truth
- [Plan](plan.md) — architecture, database schema, endpoint catalog, phases & decisions
- [Decision log](backend/docs/decisions.md)
- [API changelog](backend/docs/API_CHANGELOG.md)
- [Environment template](backend/.env.example)

Validate the contract from the repository root:

```bash
npx --yes @redocly/cli@latest lint backend/docs/openapi.yaml --config backend/docs/redocly.yaml
```

---

## ▲ Deploying on Vercel

- Set the Vercel **Root Directory** to `client-ui`.
- Vercel detects `pnpm-lock.yaml` and builds with `pnpm` automatically.
- Enable **Web Analytics** in the Vercel project dashboard under the **Analytics** tab to collect metrics from `<Analytics />`.

---

## 💡 Notes

- Cart state is persisted client-side in `localStorage` (`pizza-cart`) with cross-tab synchronization. The backend API contract lives in [`backend/docs/openapi.yaml`](backend/docs/openapi.yaml); architecture and phases are in [`plan.md`](plan.md).
- Static media assets (pizza cutouts, beverage cutouts, and `/Video/hero/*`) are served from `client-ui/public`.

---

## 📄 License

MIT License

---

## 👨‍💻 Author

**Jitin K**  
[GitHub](https://github.com/LoganX64)
