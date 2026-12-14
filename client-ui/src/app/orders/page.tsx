import type { Metadata } from "next";

import AccountShell from "@/components/account/account-shell";
import OrderHistory from "@/components/account/order-history";
import OrderTrackingCard from "@/components/account/order-tracking-card";
import PromoBanner from "@/components/account/promo-banner";

export const metadata: Metadata = {
  title: "My Orders",
  description: "Track your current order and view your Pizzaiolo order history.",
};

export default function OrdersPage() {
  return (
    <AccountShell
      active="orders"
      title="My"
      accent="Orders"
      subtitle="Track your orders and view your order history."
    >
      <OrderTrackingCard />
      <OrderHistory />
      <PromoBanner />
    </AccountShell>
  );
}
