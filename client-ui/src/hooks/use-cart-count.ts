'use client';

import { useEffect, useState } from 'react';

import { CART_UPDATED_EVENT, getCartCount } from '@/lib/cart';

/** Subscribes to cart updates in localStorage and returns the live item count. */
export function useCartCount(): number {
    const [cartCount, setCartCount] = useState(0);

    useEffect(() => {
        const syncCartCount = () => setCartCount(getCartCount());

        syncCartCount();
        window.addEventListener(CART_UPDATED_EVENT, syncCartCount);
        window.addEventListener('storage', syncCartCount);

        return () => {
            window.removeEventListener(CART_UPDATED_EVENT, syncCartCount);
            window.removeEventListener('storage', syncCartCount);
        };
    }, []);

    return cartCount;
}
