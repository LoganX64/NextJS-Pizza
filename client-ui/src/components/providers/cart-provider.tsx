'use client';

import {
    createContext,
    useCallback,
    useContext,
    useEffect,
    useMemo,
    useState,
    type ReactNode,
} from 'react';

import { endpoints } from '@/lib/api';
import type { Cart, CartAddRequest } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';
import { useSession } from './session-provider';

export class LoginRequiredError extends Error {
    constructor() {
        super('Please sign in to use your cart.');
        this.name = 'LoginRequiredError';
    }
}

interface CartContextValue {
    cart: Cart | null;
    itemCount: number;
    loading: boolean;
    error: string | null;
    refresh: () => Promise<Cart | null>;
    applyCart: (cart: Cart) => void;
    addItem: (body: CartAddRequest) => Promise<Cart>;
    updateItem: (itemId: string, quantity: number) => Promise<Cart>;
    removeItem: (itemId: string) => Promise<Cart>;
    clear: () => Promise<void>;
}

const CartContext = createContext<CartContextValue | null>(null);

export function CartProvider({ children }: { children: ReactNode }) {
    const { status, isAuthenticated, user } = useSession();
    const [cart, setCart] = useState<Cart | null>(null);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const applyCart = useCallback((next: Cart) => {
        setCart(next);
        setError(null);
    }, []);

    const refresh = useCallback(async (): Promise<Cart | null> => {
        if (!isAuthenticated) {
            setCart(null);
            return null;
        }
        setLoading(true);
        try {
            const next = await endpoints.cart.get();
            setCart(next);
            setError(null);
            return next;
        } catch (err) {
            setError(getErrorMessage(err, 'Unable to load your cart.'));
            return null;
        } finally {
            setLoading(false);
        }
    }, [isAuthenticated]);

    useEffect(() => {
        if (status === 'loading') return;

        if (!isAuthenticated) {
            setCart(null);
            setError(null);
            setLoading(false);
            return;
        }

        let cancelled = false;
        setLoading(true);
        endpoints.cart
            .get()
            .then((next) => {
                if (cancelled) return;
                setCart(next);
                setError(null);
            })
            .catch((err) => {
                if (cancelled) return;
                setError(getErrorMessage(err, 'Unable to load your cart.'));
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });

        return () => {
            cancelled = true;
        };
    }, [status, isAuthenticated, user?.id]);

    const addItem = useCallback(
        async (body: CartAddRequest) => {
            if (!isAuthenticated) throw new LoginRequiredError();
            const next = await endpoints.cart.addItem(body);
            setCart(next);
            setError(null);
            return next;
        },
        [isAuthenticated]
    );

    const updateItem = useCallback(
        async (itemId: string, quantity: number) => {
            if (!isAuthenticated) throw new LoginRequiredError();
            const next =
                quantity <= 0
                    ? await endpoints.cart.removeItem(itemId)
                    : await endpoints.cart.updateItem(itemId, { quantity });
            setCart(next);
            setError(null);
            return next;
        },
        [isAuthenticated]
    );

    const removeItem = useCallback(
        async (itemId: string) => {
            if (!isAuthenticated) throw new LoginRequiredError();
            const next = await endpoints.cart.removeItem(itemId);
            setCart(next);
            setError(null);
            return next;
        },
        [isAuthenticated]
    );

    const clear = useCallback(async () => {
        if (!isAuthenticated) throw new LoginRequiredError();
        await endpoints.cart.clear();
        const next = await endpoints.cart.get();
        setCart(next);
        setError(null);
    }, [isAuthenticated]);

    const value = useMemo<CartContextValue>(
        () => ({
            cart,
            itemCount: cart?.itemCount ?? 0,
            loading,
            error,
            refresh,
            applyCart,
            addItem,
            updateItem,
            removeItem,
            clear,
        }),
        [cart, loading, error, refresh, applyCart, addItem, updateItem, removeItem, clear]
    );

    return <CartContext.Provider value={value}>{children}</CartContext.Provider>;
}

export function useCart(): CartContextValue {
    const context = useContext(CartContext);
    if (!context) {
        throw new Error('useCart must be used within a CartProvider');
    }
    return context;
}
