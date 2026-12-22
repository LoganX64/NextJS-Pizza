'use client';

import Image from 'next/image';
import Link from 'next/link';
import { useMemo } from 'react';
import { AlertTriangle, ArrowLeft, ShoppingBasket } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { AuthGuard } from '@/components/auth/require-auth';
import { useCart } from '@/components/providers/cart-provider';
import { CartHero } from './components/cart-hero';
import { CartItemRow } from './components/cart-item-row';
import { OrderSummary } from './components/order-summary';
import { Recommendations } from './components/recommendations';

function CartContent() {
    const { cart, loading, error, refresh } = useCart();

    const exclude = useMemo(
        () =>
            (cart?.items ?? []).flatMap((item) => [item.productId, item.productSlug]).filter(Boolean),
        [cart]
    );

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
                    {loading && !cart ? (
                        <div className="rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/80 p-10 text-center text-muted-foreground">
                            Loading your cart...
                        </div>
                    ) : error && !cart ? (
                        <div
                            role="alert"
                            className="mx-auto max-w-2xl rounded-[1.75rem] border border-destructive/30 bg-white/85 px-6 py-12 text-center">
                            <p className="text-sm font-medium text-destructive">{error}</p>
                            <Button
                                type="button"
                                variant="outline"
                                className="mt-4"
                                onClick={() => void refresh()}>
                                Try again
                            </Button>
                        </div>
                    ) : !cart || cart.items.length === 0 ? (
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
                            {cart.warnings.length > 0 && (
                                <div
                                    role="alert"
                                    className="mb-6 space-y-2 rounded-2xl border border-amber-300/80 bg-amber-50 px-4 py-3 text-sm text-amber-900">
                                    {cart.warnings.map((warning, index) => (
                                        <p
                                            key={`${warning.code}-${warning.itemId ?? index}`}
                                            className="flex items-start gap-2">
                                            <AlertTriangle
                                                className="mt-0.5 h-4 w-4 shrink-0"
                                                aria-hidden="true"
                                            />
                                            <span>{warning.message}</span>
                                        </p>
                                    ))}
                                </div>
                            )}

                            {error && (
                                <p role="alert" className="mb-4 text-sm font-medium text-destructive">
                                    {error}
                                </p>
                            )}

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
                                            <span
                                                aria-hidden="true"
                                                className="ml-1 h-px flex-1 bg-primary/60"
                                            />
                                        </div>

                                        <ul className="mt-5 divide-y divide-[#e7d5b5]/70">
                                            {cart.items.map((item) => (
                                                <CartItemRow key={item.id} item={item} />
                                            ))}
                                        </ul>
                                    </div>

                                    <Link
                                        href="/"
                                        className="mt-5 inline-flex items-center gap-2 text-sm font-extrabold text-basil transition-colors hover:text-primary sm:text-base">
                                        <ArrowLeft className="h-5 w-5" aria-hidden="true" />
                                        Continue Shopping
                                    </Link>
                                </div>

                                <OrderSummary cart={cart} />
                            </div>

                            <Recommendations exclude={exclude} />
                        </>
                    )}
                </div>
            </div>
        </>
    );
}

export default function CartPage() {
    return (
        <AuthGuard>
            <CartContent />
        </AuthGuard>
    );
}
