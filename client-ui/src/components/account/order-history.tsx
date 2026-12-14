import Image from "next/image";
import Link from "next/link";
import { ArrowRight, Check, ClipboardList } from "lucide-react";

import { Button } from "@/components/ui/button";
import { orderHistory, type HistoryOrder } from "@/data/orders";

const OrderRow = ({ order }: { order: HistoryOrder }) => (
  <li className="grid gap-4 rounded-[18px] border border-[#e7d5b5]/80 bg-white/90 p-4 shadow-sm sm:grid-cols-[110px_minmax(0,1fr)] lg:grid-cols-[120px_minmax(0,1.35fr)_minmax(0,0.9fr)_auto_auto] lg:items-center lg:gap-5">
    <div className="relative h-24 w-full overflow-hidden rounded-xl bg-[#2b1a12] sm:h-[86px]">
      <Image
        src={order.image}
        alt={order.imageAlt}
        fill
        sizes="120px"
        className="scale-110 object-cover"
      />
    </div>

    <div className="min-w-0">
      <p className="text-sm font-bold text-foreground sm:text-base">
        Order <span className="font-extrabold">#{order.id}</span>
      </p>
      <p className="mt-0.5 text-xs text-muted-foreground">
        Placed on: {order.placedOn}
      </p>
      <div className="mt-2 flex flex-wrap gap-1.5">
        {order.items.map((item) => (
          <span
            key={item}
            className="rounded-full bg-[#f0ece2] px-2.5 py-1 text-[11px] font-semibold text-foreground/80"
          >
            {item}
          </span>
        ))}
        {order.extraCount ? (
          <span className="rounded-full bg-[#f0ece2] px-2.5 py-1 text-[11px] font-semibold text-foreground/80">
            +{order.extraCount} more
          </span>
        ) : null}
      </div>
    </div>

    <div className="lg:px-2">
      <span className="inline-flex items-center gap-1.5 rounded-full bg-[#e6f3e2] px-3 py-1 text-xs font-extrabold text-basil">
        <Check className="h-3.5 w-3.5" aria-hidden="true" />
        Delivered
      </span>
      <p className="mt-1.5 text-[11px] text-muted-foreground">
        on {order.deliveredOn}
      </p>
    </div>

    <div className="text-lg font-extrabold text-foreground lg:border-l lg:border-[#e7d5b5]/70 lg:px-5">
      {order.amount}
    </div>

    <Button
      variant="outline"
      size="sm"
      className="h-auto justify-self-start rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5 lg:justify-self-end"
    >
      View Details
      <ArrowRight className="h-4 w-4" aria-hidden="true" />
    </Button>
  </li>
);

const OrderHistory = () => (
  <section className="mt-8">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex items-center gap-3">
        <ClipboardList className="h-6 w-6 text-basil sm:h-7 sm:w-7" aria-hidden="true" />
        <h2 className="font-display text-2xl font-bold italic text-foreground sm:text-3xl">
          Order History
        </h2>
      </div>
      <Link
        href="/orders"
        className="inline-flex items-center gap-1.5 text-sm font-extrabold text-basil transition-colors hover:text-primary"
      >
        View All Orders
        <ArrowRight className="h-4 w-4" aria-hidden="true" />
      </Link>
    </div>

    <ul className="mt-4 space-y-3">
      {orderHistory.map((order) => (
        <OrderRow key={order.id} order={order} />
      ))}
    </ul>
  </section>
);

export default OrderHistory;
