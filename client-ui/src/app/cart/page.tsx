'use client';

import Link from 'next/link';
import { useEffect, useMemo, useState } from 'react';
import { ShoppingBasket, Trash2 } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { ProductImage } from '@/components/custom/product-image';
import { QuantityStepper } from '@/components/custom/quantity-stepper';
import type { CartItem } from '@/lib/cart';
import {
    CART_UPDATED_EVENT,
    clearCart,
    getCart,
    removeFromCart,
    updateCartItemQuantity,
} from '@/lib/cart';

const capitalize = (value: string) => value.charAt(0).toUpperCase() + value.slice(1);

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

    if (!isLoaded) {
        return (
            <section className="container py-8 sm:py-12">
                <p className="text-muted-foreground">Loading your cart...</p>
            </section>
        );
    }

    if (cart.length === 0) {
        return (
            <section className="container py-8 sm:py-12">
                <Card className="flex flex-col items-center justify-center gap-4 p-8 text-center sm:p-12 md:p-16">
                    <ShoppingBasket className="h-14 w-14 text-primary" />
                    <h1 className="text-2xl font-bold">Your cart is empty</h1>
                    <p className="text-muted-foreground">
                        Add a delicious pizza from our menu to get started.
                    </p>
                    <Button asChild className="mt-2">
                        <Link href="/">Browse the menu</Link>
                    </Button>
                </Card>
            </section>
        );
    }

    return (
        <section className="container py-8 sm:py-12">
            <div className="flex flex-wrap items-center justify-between gap-4">
                <div>
                    <h1 className="text-2xl font-black sm:text-3xl">Your Cart</h1>
                    <p className="mt-1 text-muted-foreground">
                        {totalItems} {totalItems === 1 ? 'item' : 'items'}
                    </p>
                </div>
                <Button variant="outline" onClick={clearCart}>
                    Clear cart
                </Button>
            </div>

            <div className="mt-8 grid grid-cols-1 gap-8 lg:grid-cols-[1fr_360px]">
                <div className="space-y-4">
                    {cart.map((item) => (
                        <Card key={item.id} className="flex flex-col gap-4 p-4 sm:flex-row sm:items-center">
                            <div className="flex flex-1 items-center gap-4">
                                <ProductImage
                                    src={item.image}
                                    alt={item.name}
                                    size={88}
                                    className="shrink-0"
                                    icon={item.category === 'beverage' ? 'beverage' : item.category === 'side' ? 'side' : 'pizza'}
                                />
                                <div className="min-w-0 flex-1">
                                    <h2 className="font-bold">{item.name}</h2>
                                    {item.size && item.crust && (
                                        <p className="text-sm text-muted-foreground">
                                            {capitalize(item.size)} • {capitalize(item.crust)} crust
                                        </p>
                                    )}
                                    {item.toppings.length > 0 && (
                                        <p className="text-sm text-muted-foreground">
                                            Toppings: {item.toppings.map((topping) => topping.name).join(', ')}
                                        </p>
                                    )}
                                    <p className="mt-1 text-sm">₹{item.unitPrice} each</p>
                                </div>
                            </div>
                            <div className="flex items-center justify-between gap-3 border-t border-stone-100 pt-3 sm:border-t-0 sm:pt-0 sm:gap-4">
                                <QuantityStepper
                                    quantity={item.quantity}
                                    onDecrease={() => updateCartItemQuantity(item.id, item.quantity - 1)}
                                    onIncrease={() => updateCartItemQuantity(item.id, item.quantity + 1)}
                                    decreaseLabel={`Decrease ${item.name} quantity`}
                                    increaseLabel={`Increase ${item.name} quantity`}
                                />
                                <div className="flex items-center gap-2 sm:gap-3">
                                    <p className="font-bold sm:w-20 sm:text-right">
                                        ₹{item.unitPrice * item.quantity}
                                    </p>
                                    <Button
                                        variant="ghost"
                                        size="icon"
                                        onClick={() => removeFromCart(item.id)}
                                        aria-label={`Remove ${item.name}`}
                                    >
                                        <Trash2 />
                                    </Button>
                                </div>
                            </div>
                        </Card>
                    ))}
                </div>

                <Card className="h-fit p-6">
                    <h2 className="text-xl font-bold">Order summary</h2>
                    <div className="mt-4 space-y-2 text-sm">
                        <div className="flex justify-between">
                            <span>Items</span>
                            <span>{totalItems}</span>
                        </div>
                        <div className="flex justify-between">
                            <span>Subtotal</span>
                            <span>₹{subtotal}</span>
                        </div>
                        <div className="flex justify-between">
                            <span>Delivery</span>
                            <span className="font-medium text-primary">Free</span>
                        </div>
                    </div>
                    <div className="mt-4 flex justify-between border-t pt-4 text-lg font-bold">
                        <span>Total</span>
                        <span>₹{subtotal}</span>
                    </div>
                    <Button className="mt-6 w-full" disabled>
                        Proceed to checkout
                    </Button>
                    <p className="mt-2 text-center text-xs text-muted-foreground">
                        Checkout will be available soon
                    </p>
                </Card>
            </div>
        </section>
    );
}
