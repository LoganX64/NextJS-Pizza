'use client';

import Image from 'next/image';
import Link from 'next/link';
import { ArrowRight, ClipboardList, CreditCard, Info, LogIn } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { useSession } from '@/components/providers/session-provider';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import type { Cart } from '@/lib/api/types';
import { formatPaise } from '@/lib/format';

type OrderSummaryProps = {
    cart: Cart;
};

export function OrderSummary({ cart }: OrderSummaryProps) {
    const { config } = useSiteConfig();
    const { isAuthenticated } = useSession();
    const hasUnavailable = cart.items.some((item) => !item.isAvailable);
    const belowMinimum = cart.amountToMinOrderPaise > 0;
    const accepting = config.isAcceptingOrders;
    const openNow = config.isOpenNow;

    const blockers: string[] = [];
    if (!accepting) blockers.push("We're not accepting orders right now.");
    if (belowMinimum) {
        blockers.push(
            `Add ${formatPaise(cart.amountToMinOrderPaise)} more to reach the minimum order of ${formatPaise(cart.minOrderPaise)}.`
        );
    }
    if (hasUnavailable) {
        blockers.push('Remove unavailable items before checking out.');
    }

    const closedNotice =
        accepting && !openNow ? "We're currently outside regular opening hours." : null;

    const canCheckout = blockers.length === 0 && cart.items.length > 0;

    const threshold = cart.freeDeliveryThresholdPaise;
    const showFreeDeliveryProgress = threshold != null && threshold > 0;
    const freeDeliveryUnlocked = showFreeDeliveryProgress && cart.amountToFreeDeliveryPaise <= 0;

    return (
        <aside className="h-fit rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/85 p-5 sm:p-6">
            <div className="flex items-center gap-3">
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-basil/20 bg-basil/5 text-basil">
                    <ClipboardList className="h-5 w-5" aria-hidden="true" />
                </span>
                <h2 className="font-display text-2xl font-bold italic leading-tight text-basil sm:text-3xl">
                    Order Summary
                </h2>
            </div>

            <div className="mt-6 space-y-3 text-sm sm:text-base">
                <div className="flex justify-between gap-4">
                    <span className="text-muted-foreground">
                        Subtotal ({cart.itemCount} {cart.itemCount === 1 ? 'item' : 'items'})
                    </span>
                    <span className="font-bold">{formatPaise(cart.subtotalPaise)}</span>
                </div>
                <div className="flex justify-between gap-4">
                    <span className="text-muted-foreground">Delivery Fee</span>
                    <span className="font-bold">
                        {cart.deliveryFeePaise === 0 ? 'Free' : formatPaise(cart.deliveryFeePaise)}
                    </span>
                </div>
                {cart.discountPaise > 0 && (
                    <div className="flex justify-between gap-4">
                        <span className="text-muted-foreground">Discount</span>
                        <span className="font-bold text-basil">
                            -{formatPaise(cart.discountPaise)}
                        </span>
                    </div>
                )}
                {cart.taxPaise > 0 && (
                    <div className="flex justify-between gap-4">
                        <span className="text-muted-foreground">Taxes</span>
                        <span className="font-bold">{formatPaise(cart.taxPaise)}</span>
                    </div>
                )}
            </div>

            {showFreeDeliveryProgress && (
                <div className="mt-4 rounded-2xl bg-[#eef1e6] px-4 py-3 text-xs font-medium text-basil">
                    {freeDeliveryUnlocked
                        ? "You've unlocked free delivery!"
                        : `Add ${formatPaise(cart.amountToFreeDeliveryPaise)} more for free delivery.`}
                </div>
            )}

            <div className="mt-4 border-t border-dashed border-[#e7d5b5] pt-4">
                <div className="flex items-baseline justify-between gap-4">
                    <span className="font-extrabold">Total Amount</span>
                    <span className="font-display text-2xl font-extrabold text-primary sm:text-3xl">
                        {formatPaise(cart.totalPaise)}
                    </span>
                </div>
            </div>

            {closedNotice ? (
                <div
                    role="status"
                    className="mt-4 flex items-start gap-2 rounded-2xl border border-[#e7d5b5] bg-cream/70 px-4 py-3 text-xs font-medium text-basil">
                    <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    <span>{closedNotice}</span>
                </div>
            ) : null}

            {blockers.length > 0 ? (
                <div
                    role="status"
                    className="mt-4 space-y-1.5 rounded-2xl border border-amber-300/70 bg-amber-50 px-4 py-3 text-xs font-medium text-amber-900">
                    {blockers.map((blocker) => (
                        <p key={blocker} className="flex items-start gap-2">
                            <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                            <span>{blocker}</span>
                        </p>
                    ))}
                </div>
            ) : null}

            {canCheckout ? (
                isAuthenticated ? (
                    <Button
                        asChild
                        className="mt-5 h-12 w-full bg-primary text-base font-bold shadow-[0_12px_24px_-12px_rgba(177,26,18,0.9)] hover:bg-primary/90">
                        <Link href="/checkout">
                            <CreditCard className="h-5 w-5" aria-hidden="true" />
                            Proceed to Checkout
                            <ArrowRight className="h-5 w-5" aria-hidden="true" />
                        </Link>
                    </Button>
                ) : (
                    <Button
                        asChild
                        className="mt-5 h-12 w-full bg-primary text-base font-bold shadow-[0_12px_24px_-12px_rgba(177,26,18,0.9)] hover:bg-primary/90">
                        <Link href={`/login?next=${encodeURIComponent('/checkout')}`}>
                            <LogIn className="h-5 w-5" aria-hidden="true" />
                            Sign in to Checkout
                            <ArrowRight className="h-5 w-5" aria-hidden="true" />
                        </Link>
                    </Button>
                )
            ) : (
                <Button
                    type="button"
                    disabled
                    className="mt-5 h-12 w-full bg-primary text-base font-bold shadow-[0_12px_24px_-12px_rgba(177,26,18,0.9)] hover:bg-primary/90">
                    <CreditCard className="h-5 w-5" aria-hidden="true" />
                    Proceed to Checkout
                    <ArrowRight className="h-5 w-5" aria-hidden="true" />
                </Button>
            )}

            {!isAuthenticated && canCheckout && (
                <p className="mt-2 text-center text-xs font-medium text-muted-foreground">
                    You can add items as a guest. Sign in to place your order — your cart will
                    be saved to your account.
                </p>
            )}

            <div className="mt-4 flex items-center gap-3 rounded-2xl bg-[#eef1e6] p-4">
                <Image src="/icons/scooter.png" alt="" width={44} height={44} className="shrink-0" />
                <div>
                    <p className="text-sm font-extrabold leading-snug text-foreground">
                        Fast &amp; Fresh Delivery
                    </p>
                    <p className="text-xs text-muted-foreground">
                        In about {cart.estimatedDeliveryMinutes} mins
                    </p>
                </div>
            </div>
        </aside>
    );
}
