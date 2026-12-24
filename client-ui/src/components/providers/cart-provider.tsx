'use client';

import {
    createContext,
    useCallback,
    useContext,
    useEffect,
    useMemo,
    useRef,
    useState,
    type ReactNode,
} from 'react';

import { endpoints } from '@/lib/api';
import type { Cart, CartAddRequest, ProductCategoryType, QuoteLine } from '@/lib/api/types';
import { unavailableMessage } from '@/lib/availability';
import { getErrorMessage } from '@/lib/errors';
import {
    GUEST_CART_MAX_LINES,
    GUEST_CART_MAX_QUANTITY,
    evaluateGuestCart,
    guestLineKey,
    readGuestCartLines,
    toCartAddRequest,
    writeGuestCartLines,
    type GuestCartLine,
} from '@/lib/guest-cart';
import { useSession } from './session-provider';
import { useSiteConfig } from './site-config-provider';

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

function createPlaceholderLine(
    body: CartAddRequest,
    key: string,
    quantity: number
): GuestCartLine {
    const size = body.size ?? null;
    const crust = body.crust ?? null;
    const toppingIds = [...new Set(body.toppingIds ?? [])].filter(Boolean).sort();
    const cached: QuoteLine = {
        productId: body.productId,
        productSlug: '',
        name: '',
        imageUrl: '',
        categoryType: (body.size || body.crust || toppingIds.length > 0
            ? 'pizza'
            : 'beverage') as ProductCategoryType,
        size,
        crust,
        toppings: [],
        quantity,
        unitPricePaise: 0,
        lineTotalPaise: 0,
        isAvailable: true,
        unavailableReason: null,
    };
    return {
        key,
        productId: body.productId,
        size,
        crust,
        toppingIds,
        quantity,
        cached,
    };
}

export function CartProvider({ children }: { children: ReactNode }) {
    const { status, isAuthenticated, user } = useSession();
    const { config } = useSiteConfig();
    const configRef = useRef(config);
    configRef.current = config;

    const [cart, setCart] = useState<Cart | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const guestLinesRef = useRef<GuestCartLine[]>([]);

    const applyCart = useCallback((next: Cart) => {
        setCart(next);
        setError(null);
    }, []);

    const commitGuestCart = useCallback((lines: GuestCartLine[], nextCart: Cart) => {
        guestLinesRef.current = lines;
        writeGuestCartLines(lines);
        setCart(nextCart);
        setError(null);
    }, []);

    const loadGuestCart = useCallback(async (): Promise<Cart | null> => {
        try {
            const stored = readGuestCartLines();
            const { cart: nextCart, lines } = await evaluateGuestCart(stored, configRef.current);
            guestLinesRef.current = lines;
            writeGuestCartLines(lines);
            setCart(nextCart);
            setError(null);
            return nextCart;
        } catch (err) {
            setError(getErrorMessage(err, 'Unable to load your cart.'));
            return null;
        }
    }, []);

    const refresh = useCallback(async (): Promise<Cart | null> => {
        if (!isAuthenticated) {
            setLoading(true);
            try {
                return await loadGuestCart();
            } finally {
                setLoading(false);
            }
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
    }, [isAuthenticated, loadGuestCart]);

    useEffect(() => {
        if (status === 'loading') return;

        let cancelled = false;

        const run = async () => {
            if (!isAuthenticated) {
                setLoading(true);
                try {
                    const stored = readGuestCartLines();
                    const { cart: nextCart, lines } = await evaluateGuestCart(
                        stored,
                        configRef.current
                    );
                    if (cancelled) return;
                    guestLinesRef.current = lines;
                    writeGuestCartLines(lines);
                    setCart(nextCart);
                    setError(null);
                } catch (err) {
                    if (cancelled) return;
                    setError(getErrorMessage(err, 'Unable to load your cart.'));
                } finally {
                    if (!cancelled) setLoading(false);
                }
                return;
            }

            // Signed in: hide any guest cart snapshot while it is merged into
            // the authenticated server cart.
            setLoading(true);
            setCart(null);
            setError(null);

            let mergeError: string | null = null;
            let cancelledMerge = false;

            const guestLines = readGuestCartLines();
            if (guestLines.length > 0) {
                const failedLines: GuestCartLine[] = [];
                for (const line of guestLines) {
                    if (cancelled) {
                        cancelledMerge = true;
                        break;
                    }
                    try {
                        await endpoints.cart.addItem(toCartAddRequest(line));
                    } catch (err) {
                        failedLines.push(line);
                        if (!mergeError) {
                            mergeError = getErrorMessage(
                                err,
                                'Some items from your guest cart could not be added.'
                            );
                        }
                    }
                }
                if (!cancelledMerge) {
                    guestLinesRef.current = failedLines;
                    writeGuestCartLines(failedLines);
                    if (failedLines.length > 0 && !mergeError) {
                        mergeError = 'Some items from your guest cart could not be added.';
                    }
                }
            }

            if (cancelled) return;

            try {
                const nextCart = await endpoints.cart.get();
                if (cancelled) return;
                setCart(nextCart);
                setError(mergeError);
            } catch (err) {
                if (cancelled) return;
                setError(getErrorMessage(err, 'Unable to load your cart.'));
            } finally {
                if (!cancelled) setLoading(false);
            }
        };

        void run();

        return () => {
            cancelled = true;
        };
    }, [status, isAuthenticated, user?.id]);

    const addItem = useCallback(
        async (body: CartAddRequest) => {
            if (isAuthenticated) {
                const next = await endpoints.cart.addItem(body);
                setCart(next);
                setError(null);
                return next;
            }

            const quantity = body.quantity ?? 1;
            if (!Number.isInteger(quantity) || quantity < 1 || quantity > GUEST_CART_MAX_QUANTITY) {
                throw new Error(`You can add up to ${GUEST_CART_MAX_QUANTITY} of this item.`);
            }

            const key = guestLineKey(body.productId, body.size, body.crust, body.toppingIds);
            const current = guestLinesRef.current;
            const existingIndex = current.findIndex((line) => line.key === key);
            const mergedQuantity =
                (existingIndex >= 0 ? current[existingIndex].quantity : 0) + quantity;
            if (mergedQuantity > GUEST_CART_MAX_QUANTITY) {
                throw new Error(`You can add up to ${GUEST_CART_MAX_QUANTITY} of this item.`);
            }

            let candidate: GuestCartLine[];
            let addedIndex: number;
            if (existingIndex >= 0) {
                addedIndex = existingIndex;
                candidate = current.map((line, index) =>
                    index === existingIndex ? { ...line, quantity: mergedQuantity } : line
                );
            } else {
                if (current.length >= GUEST_CART_MAX_LINES) {
                    throw new Error(
                        `Your cart can hold up to ${GUEST_CART_MAX_LINES} different items.`
                    );
                }
                addedIndex = current.length;
                candidate = [
                    ...current,
                    createPlaceholderLine(body, key, mergedQuantity),
                ];
            }

            const { cart: nextCart, lines } = await evaluateGuestCart(
                candidate,
                configRef.current
            );
            const addedItem = nextCart.items[addedIndex];
            if (addedItem && !addedItem.isAvailable) {
                throw new Error(unavailableMessage(addedItem.unavailableReason));
            }

            commitGuestCart(lines, nextCart);
            return nextCart;
        },
        [isAuthenticated, commitGuestCart]
    );

    const updateItem = useCallback(
        async (itemId: string, quantity: number) => {
            if (isAuthenticated) {
                const next =
                    quantity <= 0
                        ? await endpoints.cart.removeItem(itemId)
                        : await endpoints.cart.updateItem(itemId, { quantity });
                setCart(next);
                setError(null);
                return next;
            }

            if (quantity > GUEST_CART_MAX_QUANTITY) {
                throw new Error(`You can add up to ${GUEST_CART_MAX_QUANTITY} of this item.`);
            }

            const current = guestLinesRef.current;
            if (!current.some((line) => line.key === itemId)) {
                throw new Error('This item is no longer in your cart.');
            }

            const candidate =
                quantity <= 0
                    ? current.filter((line) => line.key !== itemId)
                    : current.map((line) =>
                        line.key === itemId ? { ...line, quantity } : line
                    );

            const { cart: nextCart, lines } = await evaluateGuestCart(
                candidate,
                configRef.current
            );
            commitGuestCart(lines, nextCart);
            return nextCart;
        },
        [isAuthenticated, commitGuestCart]
    );

    const removeItem = useCallback(
        async (itemId: string) => {
            if (isAuthenticated) {
                const next = await endpoints.cart.removeItem(itemId);
                setCart(next);
                setError(null);
                return next;
            }

            const current = guestLinesRef.current;
            const candidate = current.filter((line) => line.key !== itemId);
            const { cart: nextCart, lines } = await evaluateGuestCart(
                candidate,
                configRef.current
            );
            commitGuestCart(lines, nextCart);
            return nextCart;
        },
        [isAuthenticated, commitGuestCart]
    );

    const clear = useCallback(async () => {
        if (isAuthenticated) {
            await endpoints.cart.clear();
            const next = await endpoints.cart.get();
            setCart(next);
            setError(null);
            return;
        }

        const { cart: nextCart, lines } = await evaluateGuestCart([], configRef.current);
        commitGuestCart(lines, nextCart);
    }, [isAuthenticated, commitGuestCart]);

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
