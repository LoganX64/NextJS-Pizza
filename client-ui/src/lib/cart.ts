export type CartTopping = {
    id: string;
    name: string;
    price: number;
};

export type CartCategory = 'pizza' | 'beverage' | 'side';

export type CartItem = {
    /** Unique id for the product + selected options combination. */
    id: string;
    productId: string;
    name: string;
    image: string;
    category?: CartCategory;
    size?: string;
    crust?: string;
    toppings: CartTopping[];
    unitPrice: number;
    quantity: number;
};

export const CART_STORAGE_KEY = 'pizza-cart';
export const CART_UPDATED_EVENT = 'pizza-cart-updated';

const isBrowser = () => typeof window !== 'undefined';

export function getCart(): CartItem[] {
    if (!isBrowser()) return [];

    try {
        const rawCart = window.localStorage.getItem(CART_STORAGE_KEY);
        if (!rawCart) return [];

        const parsedCart: unknown = JSON.parse(rawCart);
        if (!Array.isArray(parsedCart)) return [];

        return parsedCart.filter((item): item is CartItem => {
            if (!item || typeof item !== 'object') return false;
            const candidate = item as Partial<CartItem>;
            return (
                typeof candidate.id === 'string' &&
                typeof candidate.productId === 'string' &&
                typeof candidate.name === 'string' &&
                typeof candidate.image === 'string' &&
                (candidate.category === undefined ||
                    candidate.category === 'pizza' ||
                    candidate.category === 'beverage' ||
                    candidate.category === 'side') &&
                (candidate.size === undefined || typeof candidate.size === 'string') &&
                (candidate.crust === undefined || typeof candidate.crust === 'string') &&
                Array.isArray(candidate.toppings) &&
                typeof candidate.unitPrice === 'number' &&
                typeof candidate.quantity === 'number'
            );
        });
    } catch {
        return [];
    }
}

function saveCart(cart: CartItem[]) {
    if (!isBrowser()) return;

    window.localStorage.setItem(CART_STORAGE_KEY, JSON.stringify(cart));
    window.dispatchEvent(new Event(CART_UPDATED_EVENT));
}

export function addToCart(item: Omit<CartItem, 'quantity'> & { quantity?: number }) {
    const quantity = item.quantity ?? 1;
    const cart = getCart();
    const existingItem = cart.find((cartItem) => cartItem.id === item.id);

    if (existingItem) {
        existingItem.quantity += quantity;
    } else {
        cart.push({ ...item, quantity });
    }

    saveCart(cart);
}

export function updateCartItemQuantity(id: string, quantity: number) {
    const cart = getCart();

    if (quantity <= 0) {
        saveCart(cart.filter((item) => item.id !== id));
        return;
    }

    saveCart(cart.map((item) => (item.id === id ? { ...item, quantity } : item)));
}

export function removeFromCart(id: string) {
    saveCart(getCart().filter((item) => item.id !== id));
}

export function clearCart() {
    saveCart([]);
}

export function getCartCount(cart: CartItem[] = getCart()) {
    return cart.reduce((total, item) => total + item.quantity, 0);
}

export function getCartSubtotal(cart: CartItem[] = getCart()) {
    return cart.reduce((total, item) => total + item.unitPrice * item.quantity, 0);
}
