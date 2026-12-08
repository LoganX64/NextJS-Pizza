import { getProductById } from '@/data/menu';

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

const isCartCategory = (value: unknown): value is CartCategory =>
    value === 'pizza' || value === 'beverage' || value === 'side';

/**
 * Rebuilds a cart item from storage, keeping the type guards close to the data
 * that comes out of localStorage.
 */
function normalizeCartItem(item: unknown): CartItem | null {
    if (!item || typeof item !== 'object') return null;

    const candidate = item as Partial<CartItem>;

    if (
        typeof candidate.id !== 'string' ||
        typeof candidate.productId !== 'string' ||
        typeof candidate.name !== 'string' ||
        (candidate.category !== undefined && !isCartCategory(candidate.category)) ||
        (candidate.size !== undefined && typeof candidate.size !== 'string') ||
        (candidate.crust !== undefined && typeof candidate.crust !== 'string') ||
        !Array.isArray(candidate.toppings) ||
        typeof candidate.unitPrice !== 'number' ||
        typeof candidate.quantity !== 'number'
    ) {
        return null;
    }

    // Carts saved by older versions may be missing the image (or hold a stale
    // path), so always trust the current menu catalog when we can resolve it.
    const menuProduct = getProductById(candidate.productId);

    return {
        id: candidate.id,
        productId: candidate.productId,
        name: candidate.name,
        image: menuProduct?.image ?? (typeof candidate.image === 'string' ? candidate.image : ''),
        category: candidate.category,
        size: candidate.size,
        crust: candidate.crust,
        toppings: candidate.toppings,
        unitPrice: candidate.unitPrice,
        quantity: candidate.quantity,
    };
}

export function getCart(): CartItem[] {
    if (!isBrowser()) return [];

    try {
        const rawCart = window.localStorage.getItem(CART_STORAGE_KEY);
        if (!rawCart) return [];

        const parsedCart: unknown = JSON.parse(rawCart);
        if (!Array.isArray(parsedCart)) return [];

        return parsedCart
            .map(normalizeCartItem)
            .filter((item): item is CartItem => item !== null);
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
    const menuImage = getProductById(item.productId)?.image;
    const image = menuImage ?? item.image ?? '';

    if (existingItem) {
        existingItem.quantity += quantity;
        existingItem.image = image;
    } else {
        cart.push({ ...item, image, quantity });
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
