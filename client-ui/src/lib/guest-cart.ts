import { endpoints } from '@/lib/api';
import type {
    Cart,
    CartAddRequest,
    CartItem,
    CartWarning,
    Quote,
    QuoteItemRequest,
    QuoteLine,
    SiteConfig,
} from '@/lib/api/types';
import { isApiError, isApiErrorCode } from '@/lib/errors';

export const GUEST_CART_STORAGE_KEY = 'pizzaiolo.guestCart.v1';

/** Maximum distinct lines / quantity per line mirrors the backend cart limits. */
export const GUEST_CART_MAX_LINES = 50;
export const GUEST_CART_MAX_QUANTITY = 20;

/**
 * A guest cart line stored in localStorage. Inputs are kept in canonical form
 * (exact fields accepted by the API) and `cached` holds the last server-quoted
 * snapshot so unavailable items can still be displayed with warnings.
 */
export interface GuestCartLine {
    key: string;
    productId: string;
    size: string | null;
    crust: string | null;
    toppingIds: string[];
    quantity: number;
    cached: QuoteLine;
}

const UNAVAILABLE_MESSAGES: Record<string, string> = {
    PRODUCT_UNAVAILABLE: 'This product is currently unavailable.',
    TOPPING_UNAVAILABLE: 'One or more selected toppings are currently unavailable.',
    OPTION_UNAVAILABLE: 'One or more selected options are currently unavailable.',
};

export function unavailableMessage(reason?: string | null): string {
    if (reason && UNAVAILABLE_MESSAGES[reason]) return UNAVAILABLE_MESSAGES[reason];
    return 'This item is currently unavailable.';
}

function normalizeToppingIds(toppingIds: string[] | null | undefined): string[] {
    return [...new Set((toppingIds ?? []).map((id) => id.trim()).filter(Boolean))].sort();
}

export function guestLineKey(
    productId: string,
    size?: string | null,
    crust?: string | null,
    toppingIds?: string[] | null
): string {
    return [
        productId.trim(),
        (size ?? '').trim(),
        (crust ?? '').trim(),
        normalizeToppingIds(toppingIds).join(','),
    ].join('|');
}

export function toQuoteItemRequest(line: GuestCartLine): QuoteItemRequest {
    return {
        productId: line.productId,
        size: line.size,
        crust: line.crust,
        toppingIds: line.toppingIds,
        quantity: line.quantity,
    };
}

export function toCartAddRequest(line: GuestCartLine): CartAddRequest {
    return {
        productId: line.productId,
        size: line.size,
        crust: line.crust,
        toppingIds: line.toppingIds,
        quantity: line.quantity,
    };
}

export function readGuestCartLines(): GuestCartLine[] {
    if (typeof window === 'undefined') return [];
    try {
        const raw = window.localStorage.getItem(GUEST_CART_STORAGE_KEY);
        if (!raw) return [];
        const parsed: unknown = JSON.parse(raw);
        if (!Array.isArray(parsed)) return [];
        return parsed.filter(isGuestCartLine);
    } catch {
        return [];
    }
}

export function writeGuestCartLines(lines: GuestCartLine[]): void {
    if (typeof window === 'undefined') return;
    try {
        if (lines.length === 0) {
            window.localStorage.removeItem(GUEST_CART_STORAGE_KEY);
        } else {
            window.localStorage.setItem(GUEST_CART_STORAGE_KEY, JSON.stringify(lines));
        }
    } catch {
        // Storage may be unavailable (private mode); the cart still works in memory.
    }
}

function isGuestCartLine(value: unknown): value is GuestCartLine {
    if (!value || typeof value !== 'object') return false;
    const line = value as Partial<GuestCartLine>;
    return (
        typeof line.key === 'string' &&
        typeof line.productId === 'string' &&
        typeof line.quantity === 'number' &&
        Number.isInteger(line.quantity) &&
        line.quantity >= 1 &&
        line.quantity <= GUEST_CART_MAX_QUANTITY &&
        Array.isArray(line.toppingIds) &&
        Boolean(line.cached) &&
        typeof line.cached === 'object'
    );
}

function emptyQuote(config: SiteConfig): Quote {
    const threshold = config.freeDeliveryThresholdPaise ?? null;
    return {
        lines: [],
        subtotalPaise: 0,
        deliveryFeePaise: 0,
        discountPaise: 0,
        taxPaise: 0,
        totalPaise: 0,
        currency: config.currency,
        freeDeliveryThresholdPaise: threshold,
        amountToFreeDeliveryPaise: threshold != null && threshold > 0 ? threshold : 0,
        minOrderPaise: config.minOrderPaise,
        amountToMinOrderPaise: config.minOrderPaise > 0 ? config.minOrderPaise : 0,
        estimatedDeliveryMinutes: config.estimatedDeliveryMinutes,
    };
}

function buildCart(
    quote: Quote,
    items: CartItem[],
    warnings: CartWarning[],
    updatedAt: string
): Cart {
    const itemCount = items.reduce((total, item) => total + item.quantity, 0);
    return {
        id: null,
        items,
        itemCount,
        subtotalPaise: quote.subtotalPaise,
        deliveryFeePaise: quote.deliveryFeePaise,
        discountPaise: quote.discountPaise,
        taxPaise: quote.taxPaise,
        totalPaise: quote.totalPaise,
        currency: quote.currency,
        freeDeliveryThresholdPaise: quote.freeDeliveryThresholdPaise,
        amountToFreeDeliveryPaise: quote.amountToFreeDeliveryPaise,
        minOrderPaise: quote.minOrderPaise,
        amountToMinOrderPaise: quote.amountToMinOrderPaise,
        warnings,
        estimatedDeliveryMinutes: quote.estimatedDeliveryMinutes,
        updatedAt,
    };
}

export interface EvaluatedGuestCart {
    cart: Cart;
    lines: GuestCartLine[];
}

/**
 * Prices guest cart lines through the public `POST /pricing/quote` endpoint so
 * totals always come from the server. Unavailable products produce a 409 from
 * the quote endpoint; those lines are kept in the cart as unavailable with a
 * warning (matching the authenticated server cart behaviour) and the remaining
 * lines are re-quoted.
 */
export async function evaluateGuestCart(
    lines: GuestCartLine[],
    config: SiteConfig
): Promise<EvaluatedGuestCart> {
    const now = new Date().toISOString();
    if (lines.length === 0) {
        return { cart: buildCart(emptyQuote(config), [], [], now), lines: [] };
    }

    const resolved: (QuoteLine | null)[] = new Array(lines.length).fill(null);
    let pending = lines.map((line, index) => ({ line, index }));
    let lastQuote: Quote | null = null;

    while (pending.length > 0) {
        try {
            const quote = await endpoints.pricing.quote({
                items: pending.map(({ line }) => toQuoteItemRequest(line)),
            });
            lastQuote = quote;
            quote.lines.forEach((quoteLine, i) => {
                const target = pending[i];
                if (target) resolved[target.index] = quoteLine;
            });
            pending = [];
        } catch (err) {
            if (!isApiErrorCode(err, 'PRODUCT_UNAVAILABLE') || !isApiError(err)) {
                throw err;
            }
            const badIndices = new Set<number>();
            for (const detail of err.details ?? []) {
                const match = /^items\[(\d+)\]/.exec(detail.field ?? '');
                if (match) badIndices.add(Number(match[1]));
            }
            if (badIndices.size === 0) throw err;
            pending = pending.filter((entry, index) => {
                if (!badIndices.has(index)) return true;
                resolved[entry.index] = null;
                return false;
            });
        }
    }

    const items: CartItem[] = [];
    const warnings: CartWarning[] = [];
    const nextLines: GuestCartLine[] = [];

    for (let i = 0; i < lines.length; i += 1) {
        const original = lines[i];
        const quoteLine = resolved[i];

        if (quoteLine) {
            const quantity = original.quantity;
            const toppingIds = quoteLine.toppings
                .map((topping) => topping.id ?? topping.slug ?? '')
                .filter(Boolean);
            const key = guestLineKey(
                quoteLine.productId,
                quoteLine.size,
                quoteLine.crust,
                toppingIds
            );
            const folded: QuoteLine = {
                ...quoteLine,
                quantity,
                lineTotalPaise: quoteLine.unitPricePaise * quantity,
            };
            const item: CartItem = {
                ...folded,
                id: key,
                customizationKey: key,
            };
            items.push(item);
            nextLines.push({
                key,
                productId: folded.productId,
                size: folded.size ?? null,
                crust: folded.crust ?? null,
                toppingIds: normalizeToppingIds(toppingIds),
                quantity,
                cached: folded,
            });
            if (!folded.isAvailable) {
                const code = (folded.unavailableReason ??
                    'PRODUCT_UNAVAILABLE') as CartWarning['code'];
                warnings.push({
                    code,
                    itemId: key,
                    message: unavailableMessage(folded.unavailableReason),
                });
            }
        } else {
            // The product itself is unavailable (409 from the quote endpoint).
            const cached = original.cached;
            const quantity = original.quantity;
            const folded: QuoteLine = {
                ...cached,
                quantity,
                lineTotalPaise: cached.unitPricePaise * quantity,
                isAvailable: false,
                unavailableReason: 'PRODUCT_UNAVAILABLE',
            };
            const item: CartItem = {
                ...folded,
                id: original.key,
                customizationKey: original.key,
            };
            items.push(item);
            nextLines.push({
                ...original,
                quantity,
                cached: folded,
            });
            warnings.push({
                code: 'PRODUCT_UNAVAILABLE',
                itemId: original.key,
                message: unavailableMessage('PRODUCT_UNAVAILABLE'),
            });
        }
    }

    const quote = lastQuote ?? emptyQuote(config);
    return { cart: buildCart(quote, items, warnings, now), lines: nextLines };
}
