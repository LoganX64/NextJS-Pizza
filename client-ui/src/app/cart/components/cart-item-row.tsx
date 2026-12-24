'use client';

import { useState } from 'react';
import Image from 'next/image';
import { Minus, Plus } from 'lucide-react';

import { ProductImage } from '@/components/custom/product-image';
import { useCart } from '@/components/providers/cart-provider';
import type { CartItem } from '@/lib/api/types';
import { unavailableMessage } from '@/lib/availability';
import { getErrorMessage } from '@/lib/errors';
import { formatPaise } from '@/lib/format';

const capitalize = (value: string) => value.charAt(0).toUpperCase() + value.slice(1);

type CartItemRowProps = {
    item: CartItem;
};

export function CartItemRow({ item }: CartItemRowProps) {
    const { updateItem, removeItem } = useCart();
    const [pending, setPending] = useState(false);
    const [error, setError] = useState('');

    const customization = [
        item.size ? capitalize(item.size) : null,
        item.crust ? `${capitalize(item.crust)} crust` : null,
        ...item.toppings.map((topping) => topping.name),
    ]
        .filter(Boolean)
        .join(' • ');

    const run = async (action: () => Promise<unknown>) => {
        if (pending) return;
        setPending(true);
        setError('');
        try {
            await action();
        } catch (err) {
            setError(getErrorMessage(err, 'Unable to update your cart.'));
        } finally {
            setPending(false);
        }
    };

    const unavailable = !item.isAvailable;

    return (
        <li className="flex flex-col gap-4 py-5 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:gap-6">
            <div className="flex min-w-0 flex-1 items-start gap-4 sm:items-center">
                <div className="flex h-24 w-24 shrink-0 items-center justify-center rounded-2xl bg-[#f4e7cd]/70 sm:h-28 sm:w-28">
                    <ProductImage
                        src={item.imageUrl}
                        alt={item.name}
                        size={96}
                        icon={item.categoryType}
                        className="object-contain"
                    />
                </div>

                <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-lg font-extrabold leading-snug text-foreground sm:text-xl">
                            {item.name}
                        </h3>
                        {unavailable && (
                            <span className="rounded-full bg-[#fbe4e0] px-2.5 py-0.5 text-[11px] font-extrabold text-primary">
                                Unavailable
                            </span>
                        )}
                    </div>
                    {customization && (
                        <p className="mt-1 text-xs leading-snug text-muted-foreground/90">
                            {customization}
                        </p>
                    )}
                    {unavailable && (
                        <p className="mt-1.5 text-xs font-medium text-primary">
                            {unavailableMessage(item.unavailableReason)}
                        </p>
                    )}
                    <p className="mt-2 text-base font-extrabold text-primary">
                        {formatPaise(item.unitPricePaise)}
                    </p>
                    {error && (
                        <p role="alert" className="mt-1.5 text-xs font-medium text-destructive">
                            {error}
                        </p>
                    )}
                </div>
            </div>

            <div className="flex items-center justify-between gap-3 sm:justify-end sm:gap-5">
                {unavailable ? (
                    <button
                        type="button"
                        disabled={pending}
                        onClick={() => run(() => removeItem(item.id))}
                        className="rounded-full border border-primary/40 px-4 py-2 text-xs font-bold text-primary transition-colors hover:bg-primary/5 disabled:cursor-not-allowed disabled:opacity-60">
                        {pending ? 'Removing…' : 'Remove item'}
                    </button>
                ) : (
                    <div className="flex items-center rounded-full border border-[#e7d5b5] bg-white p-1 shadow-sm">
                        <button
                            type="button"
                            disabled={pending}
                            onClick={() => run(() => updateItem(item.id, item.quantity - 1))}
                            aria-label={`Decrease ${item.name} quantity`}
                            className="flex h-8 w-8 items-center justify-center rounded-full text-foreground/70 transition-colors hover:bg-primary/10 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50">
                            <Minus className="h-4 w-4" aria-hidden="true" />
                        </button>
                        <span className="w-8 text-center text-sm font-extrabold" aria-live="polite">
                            {item.quantity}
                        </span>
                        <button
                            type="button"
                            disabled={pending || item.quantity >= 20}
                            onClick={() => run(() => updateItem(item.id, item.quantity + 1))}
                            aria-label={`Increase ${item.name} quantity`}
                            className="flex h-8 w-8 items-center justify-center rounded-full text-foreground/70 transition-colors hover:bg-primary/10 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50">
                            <Plus className="h-4 w-4" aria-hidden="true" />
                        </button>
                    </div>
                )}

                <p className="min-w-[4.5rem] text-right text-lg font-extrabold text-foreground sm:text-xl">
                    {formatPaise(item.lineTotalPaise)}
                </p>

                <button
                    type="button"
                    disabled={pending}
                    onClick={() => run(() => removeItem(item.id))}
                    aria-label={`Remove ${item.name}`}
                    className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-colors hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50">
                    <Image src="/icons/trash.png" alt="" width={22} height={22} />
                </button>
            </div>
        </li>
    );
}
