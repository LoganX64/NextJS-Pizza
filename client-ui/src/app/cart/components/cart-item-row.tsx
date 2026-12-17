'use client';

import Image from 'next/image';
import { Minus, Plus } from 'lucide-react';

import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import { getProductById } from '@/data/menu';
import { removeFromCart, updateCartItemQuantity } from '@/lib/cart';
import type { CartItem } from '@/lib/cart';

const capitalize = (value: string) => value.charAt(0).toUpperCase() + value.slice(1);

type CartItemRowProps = {
    item: CartItem;
};

export function CartItemRow({ item }: CartItemRowProps) {
    const product = getProductById(item.productId);
    const customization = [
        item.size ? capitalize(item.size) : null,
        item.crust ? `${capitalize(item.crust)} crust` : null,
        ...item.toppings.map((topping) => topping.name),
    ]
        .filter(Boolean)
        .join(' • ');

    return (
        <li className="flex flex-col gap-4 py-5 first:pt-0 last:pb-0 sm:flex-row sm:items-center sm:gap-6">
            <div className="flex min-w-0 flex-1 items-start gap-4 sm:items-center">
                <div className="flex h-24 w-24 shrink-0 items-center justify-center rounded-2xl bg-[#f4e7cd]/70 sm:h-28 sm:w-28">
                    <ProductImage
                        src={item.image}
                        alt={item.name}
                        size={96}
                        icon={item.category === 'beverage' ? 'beverage' : item.category === 'side' ? 'side' : 'pizza'}
                        className="object-contain"
                    />
                </div>

                <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-lg font-extrabold leading-snug text-foreground sm:text-xl">
                            {item.name}
                        </h3>
                        <DietaryBadge isVeg={product?.isVeg} />
                    </div>
                    <p className="mt-1 text-sm leading-snug text-muted-foreground">
                        {product?.description ?? 'Freshly made for you.'}
                    </p>
                    {customization && (
                        <p className="mt-1 text-xs leading-snug text-muted-foreground/90">{customization}</p>
                    )}
                    <p className="mt-2 text-base font-extrabold text-primary">₹{item.unitPrice}</p>
                </div>
            </div>

            <div className="flex items-center justify-between gap-3 sm:justify-end sm:gap-5">
                <div className="flex items-center rounded-full border border-[#e7d5b5] bg-white p-1 shadow-sm">
                    <button
                        type="button"
                        onClick={() => updateCartItemQuantity(item.id, item.quantity - 1)}
                        aria-label={`Decrease ${item.name} quantity`}
                        className="flex h-8 w-8 items-center justify-center rounded-full text-foreground/70 transition-colors hover:bg-primary/10 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <Minus className="h-4 w-4" aria-hidden="true" />
                    </button>
                    <span className="w-8 text-center text-sm font-extrabold" aria-live="polite">
                        {item.quantity}
                    </span>
                    <button
                        type="button"
                        onClick={() => updateCartItemQuantity(item.id, item.quantity + 1)}
                        aria-label={`Increase ${item.name} quantity`}
                        className="flex h-8 w-8 items-center justify-center rounded-full text-foreground/70 transition-colors hover:bg-primary/10 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                        <Plus className="h-4 w-4" aria-hidden="true" />
                    </button>
                </div>

                <p className="min-w-[4.5rem] text-right text-lg font-extrabold text-foreground sm:text-xl">
                    ₹{item.unitPrice * item.quantity}
                </p>

                <button
                    type="button"
                    onClick={() => removeFromCart(item.id)}
                    aria-label={`Remove ${item.name}`}
                    className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-colors hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                    <Image src="/icons/trash.png" alt="" width={22} height={22} />
                </button>
            </div>
        </li>
    );
}
