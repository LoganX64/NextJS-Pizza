'use client';

import { useState } from 'react';
import Image from 'next/image';
import { ArrowRight, ClipboardList, CreditCard } from 'lucide-react';

import { Button } from '@/components/ui/button';

export const DELIVERY_FEE = 49;

type OrderSummaryProps = {
    totalItems: number;
    subtotal: number;
};

export function OrderSummary({ totalItems, subtotal }: OrderSummaryProps) {
    const [showNotice, setShowNotice] = useState(false);
    const total = subtotal + DELIVERY_FEE;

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
                        Subtotal ({totalItems} {totalItems === 1 ? 'item' : 'items'})
                    </span>
                    <span className="font-bold">₹{subtotal}</span>
                </div>
                <div className="flex justify-between gap-4">
                    <span className="text-muted-foreground">Delivery Fee</span>
                    <span className="font-bold">₹{DELIVERY_FEE}</span>
                </div>
            </div>

            <div className="mt-4 border-t border-dashed border-[#e7d5b5] pt-4">
                <div className="flex items-baseline justify-between gap-4">
                    <span className="font-extrabold">Total Amount</span>
                    <span className="font-display text-2xl font-extrabold text-primary sm:text-3xl">
                        ₹{total}
                    </span>
                </div>
            </div>

            <Button
                onClick={() => setShowNotice(true)}
                className="mt-5 h-12 w-full bg-primary text-base font-bold shadow-[0_12px_24px_-12px_rgba(177,26,18,0.9)] hover:bg-primary/90"
            >
                <CreditCard className="h-5 w-5" aria-hidden="true" />
                Proceed to Checkout
                <ArrowRight className="h-5 w-5" aria-hidden="true" />
            </Button>
            {showNotice && (
                <p role="status" className="mt-2 text-center text-xs font-medium text-basil">
                    Checkout is coming soon — your cart is saved.
                </p>
            )}

            <div className="mt-4 flex items-center gap-3 rounded-2xl bg-[#eef1e6] p-4">
                <Image src="/icons/scooter.png" alt="" width={44} height={44} className="shrink-0" />
                <div>
                    <p className="text-sm font-extrabold leading-snug text-foreground">
                        Fast &amp; Fresh Delivery
                    </p>
                    <p className="text-xs text-muted-foreground">In 45 mins</p>
                </div>
            </div>
        </aside>
    );
}
