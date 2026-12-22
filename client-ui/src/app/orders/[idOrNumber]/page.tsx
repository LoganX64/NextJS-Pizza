import type { Metadata } from "next";

import AccountShell from "@/components/account/account-shell";
import { OrderDetail } from "@/components/account/order-detail";
import { AuthGuard } from "@/components/auth/require-auth";

export const metadata: Metadata = {
  title: "Order Details",
  description: "View the status, items and payment details for your Pizzaiolo order.",
  robots: {
    index: false,
    follow: true,
  },
};

export default async function OrderDetailPage({
  params,
}: {
  params: Promise<{ idOrNumber: string }>;
}) {
  const { idOrNumber } = await params;
  return (
    <AuthGuard>
      <AccountShell
        active="orders"
        title="Order"
        accent="Details"
        subtitle="Track your order and view its details."
      >
        <OrderDetail idOrNumber={decodeURIComponent(idOrNumber)} />
      </AccountShell>
    </AuthGuard>
  );
}
