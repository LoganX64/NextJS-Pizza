'use client';

import Image from 'next/image';
import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { ArrowLeft, ShoppingBasket } from 'lucide-react';

import { Button } from '@/components/ui/button';
import type { CartItem } from '@/lib/cart';
import { CART_UPDATED_EVENT, getCart } from '@/lib/cart';
import { CartHero } from './components/cart-hero';
import { CartItemRow } from './components/cart-item-row';
import { OrderSummary } from './components/order-summary';
import { Recommendations } from './components/recommendations';

export default function CartPage() {
    const [cart, setCart] = useState<CartItem[]>([]);
    const [isLoaded, setIsLoaded] = useState(false);

    useEffect(() => {
        const syncCart = () => setCart(getCart());

        syncCart();
        setIsLoaded(true);

        window.addEventListener(CART_UPDATED_EVENT, syncCart);
        window.addEventListener('storage', syncCart);

        return () => {
            window.removeEventListener(CART_UPDATED_EVENT, syncCart);
            window.removeEventListener('storage', syncCart);
        };
    }, []);

    const totalItems = useMemo(
        () => cart.reduce((total, item) => total + item.quantity, 0),
        [cart]
    );

    const subtotal = useMemo(
        () => cart.reduce((total, item) => total + item.unitPrice * item.quantity, 0),
        [cart]
    );

    const cartProductIds = useMemo(() => cart.map((item) => item.productId), [cart]);

    return (
        <>
            <CartHero />

            <div className="relative isolate overflow-hidden bg-cream pb-14 pt-10 sm:pb-20 sm:pt-14">
                <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
                    <div className="absolute -left-[22%] bottom-0 w-[60%] max-w-[720px] opacity-[0.28] mix-blend-multiply [mask-image:linear-gradient(to_top,black_50%,transparent)]">
                        <Image
                            src="/icons/images/scenes/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="h-auto w-full"
                        />
                    </div>
                    <div className="absolute -right-[24%] bottom-0 w-[60%] max-w-[720px] opacity-[0.24] mix-blend-multiply [mask-image:linear-gradient(to_top,black_50%,transparent)]">
                        <Image
                            src="/icons/images/scenes/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="h-auto w-full"
                        />
                    </div>
                </div>

                <div className="container relative z-10">
                    {!isLoaded ? (
                        <div className="rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/80 p-10 text-center text-muted-foreground">
                            Loading your cart...
                        </div>
                    ) : cart.length === 0 ? (
                        <div className="mx-auto max-w-2xl rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/85 px-6 py-14 text-center">
                            <ShoppingBasket className="mx-auto h-14 w-14 text-primary" aria-hidden="true" />
                            <h2 className="mt-4 font-display text-3xl font-bold italic text-basil">
                                Your cart is empty
                            </h2>
                            <p className="mt-2 text-sm text-muted-foreground sm:text-base">
                                Add a delicious pizza from our menu to get started.
                            </p>
                            <Button asChild className="mt-6">
                                <Link href="/">Browse the menu</Link>
                            </Button>
                        </div>
                    ) : (
                        <>
                            <div className="grid gap-6 lg:grid-cols-[minmax(0,2.1fr)_minmax(290px,1fr)] lg:gap-7">
                                <div>
                                    <div className="rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/80 p-5 sm:p-7">
                                        <div className="flex items-center gap-3">
                                            <Image
                                                src="/icons/illustrations/pizza-slice.png"
                                                alt=""
                                                width={44}
                                                height={44}
                                                className="h-9 w-9 sm:h-11 sm:w-11"
                                            />
                                            <h2 className="font-display text-2xl font-bold italic leading-tight text-basil sm:text-4xl">
                                                Cart Items
                                            </h2>
                                            <span aria-hidden="true" className="ml-1 h-px flex-1 bg-primary/60" />
                                        </div>

                                        <ul className="mt-5 divide-y divide-[#e7d5b5]/70">
                                            {cart.map((item) => (
                                                <CartItemRow key={item.id} item={item} />
                                            ))}
                                        </ul>
                                    </div>

                                    <Link
                                        href="/"
                                        className="mt-5 inline-flex items-center gap-2 text-sm font-extrabold text-basil transition-colors hover:text-primary sm:text-base"
                                    >
                                        <ArrowLeft className="h-5 w-5" aria-hidden="true" />
                                        Continue Shopping
                                    </Link>
                                </div>

                                <OrderSummary totalItems={totalItems} subtotal={subtotal} />
                            </div>

                            <Recommendations cartProductIds={cartProductIds} />
                        </>
                    )}
                </div>
            </div>
        </>
    );
}
