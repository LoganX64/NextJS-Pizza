# 🍕 Pizzaiolo

> *Crafted with Passion, Baked with Tradition.*

An Italian heritage meets modern pizzeria web application built with **Next.js 15 (App Router)**, **React 19**, **TypeScript**, and **Tailwind CSS**, featuring a responsive video hero, popular picks, dietary filtering, customizable pizzas, persistent cart management, SEO metadata, and Vercel Web Analytics.

---

## 🚀 Features

- **Video Hero Section**: Framed background video with responsive desktop/mobile MP4 sources, poster fallback, and `prefers-reduced-motion` support
- **Popular Items Spotlight**: Curated top picks with `All`, `Veg`, and `Non-Veg` filter tabs
- **Full Menu Tabs**: Browse `All`, `Veg`, `Non-Veg`, and `Beverages` (14 pizzas and 6 beverages) with dietary badges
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

## ▲ Deploying on Vercel

- Set the Vercel **Root Directory** to `client-ui`.
- Vercel detects `pnpm-lock.yaml` and builds with `pnpm` automatically.
- Enable **Web Analytics** in the Vercel project dashboard under the **Analytics** tab to collect metrics from `<Analytics />`.

---

## 💡 Notes

- Cart state is persisted client-side in `localStorage` (`pizza-cart`) with cross-tab synchronization; backend order/payment APIs can be wired in later.
- Static media assets (pizza cutouts, beverage cutouts, and `/Video/hero/*`) are served from `client-ui/public`.

---

## 📄 License

MIT License

---

## 👨‍💻 Author

**Jitin K**  
[GitHub](https://github.com/LoganX64)
