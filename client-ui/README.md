# 🍕 Pizzaiolo (`client-ui`)

> _Crafted with Passion, Baked with Tradition._

Frontend application for **Pizzaiolo**, built with **Next.js 15 (App Router)**, **React 19**, **TypeScript**, **Tailwind CSS**, and **Vercel Web Analytics**.

---

## 🚀 Features

- **Video Hero Section**: Framed background video with responsive desktop/mobile MP4 sources, poster fallback, and `prefers-reduced-motion` support
- **Popular Items Spotlight**: Ranked picks with `All`, `Veg`, and `Non-Veg` tabs
- **Full Menu Tabs**: Browse `All`, `Veg`, `Non-Veg`, and `Beverages` (14 pizzas and 6 beverages) with dietary indicators
- **Pizza Customization Dialog**: Select size (`Small`, `Medium`, `Large`), crust (`Thin`, `Thick`), and extra toppings with live price updates
- **Persistent Cart (`/cart`)**: `localStorage`-backed cart (`pizza-cart`) with live header/mobile badge counts, quantity steppers, item removal, and clear-cart actions
- **Mobile Bottom Navigation**: Quick switching between Home, Menu, Cart, and Profile sheet on small screens
- **Vercel Web Analytics**: Integrated via `@vercel/analytics/next` in `src/app/layout.tsx`

---

## 🛠 Tech Stack

| Layer           | Technology                            |
| --------------- | ------------------------------------- |
| Framework       | Next.js 15.0.8 (App Router)           |
| UI & Styling    | React 19.1.10, Tailwind CSS, Radix UI |
| Language        | TypeScript 5                          |
| Icons           | Lucide React                          |
| State & Storage | React Hooks + `localStorage`          |
| Analytics       | `@vercel/analytics`                   |

---

## 📂 Source Structure

```text
client-ui/
├── public/                 # Static assets (icons/, fonts/)
└── src/
    ├── app/
    │   ├── (home)/         # Home page + PopularItems, ProductCard, PizzaCustomizeDialog
    │   ├── cart/           # Cart page (/cart)
    │   ├── globals.css     # Tailwind & theme CSS variables
    │   └── layout.tsx      # Root layout with Header, Footer, MobileBottomNav & Analytics
    ├── components/
    │   ├── custom/         # Header, Footer, Logo, DietaryBadge, MobileBottomNav, etc.
    │   └── ui/             # Button, Card, Dialog, Label, RadioGroup, Select, Tabs
    ├── data/menu.ts        # Pizzas and beverages catalog
    ├── hooks/              # use-cart-count.ts
    └── lib/                # cart.ts and utils.ts
```

---

## ⚙️ Local Development

Run commands from inside `client-ui/`:

```bash
pnpm install
pnpm dev
```

Open [http://localhost:3000](http://localhost:3000) in your browser.

### Available Scripts

| Command      | Description                      |
| ------------ | -------------------------------- |
| `pnpm dev`   | Start Next.js development server |
| `pnpm build` | Create production build          |
| `pnpm start` | Serve production build           |
| `pnpm lint`  | Run ESLint via `next lint`       |
