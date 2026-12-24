'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import {
    AlertTriangle,
    ArrowLeft,
    CheckCircle2,
    CreditCard,
    Loader2,
    MapPin,
    Plus,
    RefreshCw,
    ShieldCheck,
} from 'lucide-react';

import { Button } from '@/components/ui/button';
import { AddressForm } from '@/components/account/address-form';
import { ProductImage } from '@/components/custom/product-image';
import { useCart } from '@/components/providers/cart-provider';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { endpoints } from '@/lib/api';
import type { Address, AddressInput, OrderRequest, QuoteItemRequest } from '@/lib/api/types';
import {
    getErrorMessage,
    getFieldErrors,
    isApiErrorCode,
    isApiErrorStatus,
} from '@/lib/errors';
import { createUuid, formatPaise } from '@/lib/format';
import { payPendingOrder } from '@/lib/payments';

type PendingOrder = {
    id: string;
    orderNumber: string;
    totalPaise: number;
};

type AddressMode = 'saved' | 'new';

function formatAddressLines(address: {
    line1: string;
    line2?: string | null;
    city: string;
    state: string;
    postalCode: string;
}) {
    return [
        address.line1,
        address.line2,
        `${address.city}, ${address.state} ${address.postalCode}`,
    ].filter(Boolean);
}

function buildOrderItems(cart: NonNullable<ReturnType<typeof useCart>['cart']>): QuoteItemRequest[] {
    return cart.items.map((item) => {
        if (item.categoryType === 'pizza') {
            const toppingIds = item.toppings
                .map((topping) => topping.id ?? topping.slug ?? null)
                .filter((value): value is string => Boolean(value));
            return {
                productId: item.productId,
                size: item.size ?? undefined,
                crust: item.crust ?? undefined,
                toppingIds,
                quantity: item.quantity,
            };
        }
        return {
            productId: item.productId,
            quantity: item.quantity,
        };
    });
}

export function CheckoutClient() {
    const router = useRouter();
    const { cart, loading: cartLoading, error: cartError, refresh, clear } = useCart();
    const { config } = useSiteConfig();

    const [addresses, setAddresses] = useState<Address[]>([]);
    const [addressesLoading, setAddressesLoading] = useState(true);
    const [addressesError, setAddressesError] = useState('');
    const [addressMode, setAddressMode] = useState<AddressMode>('saved');
    const [selectedAddressId, setSelectedAddressId] = useState('');
    const [inlineAddress, setInlineAddress] = useState<AddressInput | null>(null);
    const [showNewAddressForm, setShowNewAddressForm] = useState(false);

    const [specialInstructions, setSpecialInstructions] = useState('');
    const [submitting, setSubmitting] = useState(false);
    const [paying, setPaying] = useState(false);
    const [error, setError] = useState('');
    const [pendingOrder, setPendingOrder] = useState<PendingOrder | null>(null);
    const [completedOrderNumber, setCompletedOrderNumber] = useState('');

    const idempotencyKeyRef = useRef<string | null>(null);
    const lastCartVersionRef = useRef<string>('');

    useEffect(() => {
        if (!cart?.updatedAt) return;
        if (lastCartVersionRef.current && lastCartVersionRef.current !== cart.updatedAt) {
            idempotencyKeyRef.current = null;
        }
        lastCartVersionRef.current = cart.updatedAt;
    }, [cart?.updatedAt]);

    const loadAddresses = useCallback(async () => {
        setAddressesLoading(true);
        setAddressesError('');
        try {
            const response = await endpoints.addresses.list();
            const list = response.data ?? [];
            setAddresses(list);
            setSelectedAddressId((current) => {
                if (current && list.some((address) => address.id === current)) return current;
                const preferred = list.find((address) => address.isDefault) ?? list[0];
                return preferred?.id ?? '';
            });
            if (list.length === 0) {
                setAddressMode('new');
                setShowNewAddressForm(true);
            }
        } catch (err) {
            setAddressesError(getErrorMessage(err, 'Unable to load your saved addresses.'));
        } finally {
            setAddressesLoading(false);
        }
    }, []);

    useEffect(() => {
        void loadAddresses();
    }, [loadAddresses]);

    const blockers = useMemo(() => {
        if (!cart || cart.items.length === 0) return [];
        const list: string[] = [];
        if (!config.isAcceptingOrders) list.push("We're not accepting orders right now.");
        if (cart.amountToMinOrderPaise > 0) {
            list.push(
                `Add ${formatPaise(cart.amountToMinOrderPaise)} more to reach the minimum order of ${formatPaise(cart.minOrderPaise)}.`
            );
        }
        if (cart.items.some((item) => !item.isAvailable)) {
            list.push('Remove unavailable items from your cart before checking out.');
        }
        return list;
    }, [cart, config.isAcceptingOrders]);

    const closedNotice =
        config.isAcceptingOrders && !config.isOpenNow
            ? "We're currently outside regular opening hours."
            : null;

    const hasAddress = addressMode === 'saved' ? Boolean(selectedAddressId) : Boolean(inlineAddress);
    const canPlaceOrder =
        Boolean(cart && cart.items.length > 0) && blockers.length === 0 && hasAddress && !submitting && !paying;

    const finishPaidOrder = useCallback(
        async (orderNumber: string) => {
            setCompletedOrderNumber(orderNumber);
            try {
                await clear();
            } catch {
                // Navigation follows; the cart will refresh from the server on the next load.
            }
            router.replace(`/orders/${encodeURIComponent(orderNumber)}?placed=1`);
        },
        [clear, router]
    );

    const handleRetryPayment = async () => {
        if (!pendingOrder || paying) return;
        setPaying(true);
        setError('');
        try {
            await payPendingOrder(pendingOrder.id);
            await finishPaidOrder(pendingOrder.orderNumber);
        } catch (err) {
            setError(
                getErrorMessage(
                    err,
                    'Payment could not be completed. Your order is saved — please try again.'
                )
            );
        } finally {
            setPaying(false);
        }
    };

    const handlePlaceOrder = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        if (!cart || cart.items.length === 0 || blockers.length > 0) return;
        if (!hasAddress) {
            setError('Please choose or add a delivery address.');
            return;
        }

        setError('');
        setSubmitting(true);

        if (!idempotencyKeyRef.current) {
            idempotencyKeyRef.current = createUuid();
        }
        const key = idempotencyKeyRef.current;

        const body: OrderRequest = {
            items: buildOrderItems(cart),
            paymentMethod: 'online',
            specialInstructions: specialInstructions.trim() || null,
            ...(addressMode === 'saved'
                ? { addressId: selectedAddressId }
                : { deliveryAddress: inlineAddress }),
        };

        try {
            const created = await endpoints.orders.checkout(body, key);
            idempotencyKeyRef.current = null;
            const order = created.order;
            setPendingOrder({
                id: order.id,
                orderNumber: order.orderNumber,
                totalPaise: order.totalPaise,
            });
            setSubmitting(false);
            setPaying(true);
            try {
                await payPendingOrder(order.id);
                await finishPaidOrder(order.orderNumber);
            } catch (paymentError) {
                setError(
                    getErrorMessage(
                        paymentError,
                        `Your order #${order.orderNumber} was created but payment could not be completed. Please retry payment.`
                    )
                );
            } finally {
                setPaying(false);
            }
        } catch (err) {
            if (isApiErrorCode(err, 'PRODUCT_UNAVAILABLE')) {
                await refresh();
                idempotencyKeyRef.current = null;
                setError(
                    'Some items in your cart are no longer available. We refreshed your cart — please review it and try again.'
                );
            } else if (isApiErrorCode(err, 'MIN_ORDER_NOT_MET')) {
                await refresh();
                idempotencyKeyRef.current = null;
                setError('Your order is below the minimum order value. Please add more items.');
            } else if (isApiErrorCode(err, 'DELIVERY_AREA_NOT_SERVICEABLE')) {
                const fieldErrors = getFieldErrors(err);
                idempotencyKeyRef.current = null;
                setError(
                    fieldErrors.state ||
                        fieldErrors.postalCode ||
                        'We currently deliver only within Delhi (PIN codes starting with 110). Please update your address.'
                );
            } else if (isApiErrorCode(err, 'SERVICE_UNAVAILABLE') || isApiErrorStatus(err, 503)) {
                setError(
                    getErrorMessage(
                        err,
                        'The restaurant is not accepting orders right now. Please try again later.'
                    )
                );
            } else if (isApiErrorCode(err, 'INVALID_STATE')) {
                setError(getErrorMessage(err, 'Your cart changed. Please refresh and try again.'));
            } else {
                if (isApiErrorStatus(err, 400, 409, 422, 429)) {
                    idempotencyKeyRef.current = null;
                }
                setError(getErrorMessage(err, 'Unable to place your order. Please try again.'));
            }
            setSubmitting(false);
        }
    };

    if (completedOrderNumber) {
        return (
            <div className="bg-cream pb-16 pt-28 sm:pt-32">
                <div className="container">
                    <div className="mx-auto max-w-xl rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/90 px-6 py-12 text-center">
                        <CheckCircle2 className="mx-auto h-12 w-12 text-basil" aria-hidden="true" />
                        <h1 className="mt-4 font-display text-3xl font-bold italic text-basil">
                            Payment successful
                        </h1>
                        <p className="mt-2 text-sm text-muted-foreground">
                            Order #{completedOrderNumber} is placed. Taking you to your order…
                        </p>
                    </div>
                </div>
            </div>
        );
    }

    if (cartLoading && !cart) {
        return (
            <div className="bg-cream pb-16 pt-28 sm:pt-32">
                <div className="container">
                    <div className="mx-auto max-w-xl rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/80 p-10 text-center text-muted-foreground">
                        Loading your cart...
                    </div>
                </div>
            </div>
        );
    }

    if (cartError && !cart) {
        return (
            <div className="bg-cream pb-16 pt-28 sm:pt-32">
                <div className="container">
                    <div className="mx-auto max-w-xl rounded-[1.75rem] border border-destructive/30 bg-white/85 px-6 py-12 text-center">
                        <p className="text-sm font-medium text-destructive">{cartError}</p>
                        <Button type="button" variant="outline" className="mt-4" onClick={() => void refresh()}>
                            Try again
                        </Button>
                    </div>
                </div>
            </div>
        );
    }

    if (!pendingOrder && (!cart || cart.items.length === 0)) {
        return (
            <div className="bg-cream pb-16 pt-28 sm:pt-32">
                <div className="container">
                    <div className="mx-auto max-w-xl rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/85 px-6 py-14 text-center">
                        <h1 className="font-display text-3xl font-bold italic text-basil">
                            Your cart is empty
                        </h1>
                        <p className="mt-2 text-sm text-muted-foreground">
                            Add something delicious before checking out.
                        </p>
                        <Button asChild className="mt-6">
                            <Link href="/">Browse the menu</Link>
                        </Button>
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div className="relative isolate overflow-hidden bg-cream pb-16 pt-28 sm:pt-32">
            <div className="container relative z-10">
                <Link
                    href="/cart"
                    className="inline-flex items-center gap-2 text-sm font-extrabold text-basil transition-colors hover:text-primary">
                    <ArrowLeft className="h-4 w-4" aria-hidden="true" />
                    Back to Cart
                </Link>
                <h1 className="mt-3 font-display text-4xl font-bold italic text-basil sm:text-5xl">
                    Checkout
                </h1>

                {cartError && (
                    <div
                        role="alert"
                        className="mt-6 rounded-2xl border border-destructive/30 bg-red-50/70 px-5 py-4 text-sm font-medium text-destructive">
                        {cartError}
                    </div>
                )}

                {pendingOrder && (
                    <div
                        role="alert"
                        className="mt-6 rounded-2xl border border-amber-300 bg-amber-50 p-5 text-sm text-amber-900">
                        <div className="flex flex-wrap items-start justify-between gap-4">
                            <div>
                                <p className="font-bold">
                                    Order #{pendingOrder.orderNumber} is awaiting payment
                                </p>
                                <p className="mt-1">
                                    {error ||
                                        'Your order was created but payment is not complete yet. Retry payment to confirm your order.'}
                                </p>
                                <p className="mt-2 font-semibold">
                                    Amount due: {formatPaise(pendingOrder.totalPaise)}
                                </p>
                            </div>
                            <div className="flex flex-wrap gap-2">
                                <Button
                                    type="button"
                                    onClick={() => void handleRetryPayment()}
                                    disabled={paying}>
                                    {paying ? (
                                        <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                                    ) : (
                                        <RefreshCw className="h-4 w-4" aria-hidden="true" />
                                    )}
                                    {paying ? 'Processing…' : 'Retry Payment'}
                                </Button>
                                <Button asChild variant="outline">
                                    <Link
                                        href={`/orders/${encodeURIComponent(pendingOrder.orderNumber)}`}>
                                        View Order
                                    </Link>
                                </Button>
                            </div>
                        </div>
                    </div>
                )}

                <div className="mt-8 grid gap-6 lg:grid-cols-[minmax(0,1.6fr)_minmax(300px,1fr)] lg:gap-7">
                    <div className="space-y-6">
                        <section className="rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/85 p-5 sm:p-7">
                            <div className="flex items-center gap-3">
                                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-basil/20 bg-basil/5 text-basil">
                                    <MapPin className="h-5 w-5" aria-hidden="true" />
                                </span>
                                <h2 className="font-display text-2xl font-bold italic text-basil sm:text-3xl">
                                    Delivery Address
                                </h2>
                            </div>

                            {addressesLoading ? (
                                <p className="mt-5 text-sm text-muted-foreground">Loading addresses…</p>
                            ) : addressesError ? (
                                <div className="mt-5 rounded-xl border border-destructive/30 bg-red-50/60 p-4 text-sm text-destructive">
                                    <p>{addressesError}</p>
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        className="mt-3"
                                        onClick={() => void loadAddresses()}>
                                        Try again
                                    </Button>
                                </div>
                            ) : (
                                <div className="mt-5 space-y-3">
                                    {addresses.length > 0 && (
                                        <div className="space-y-3">
                                            {addresses.map((address) => {
                                                const selected =
                                                    addressMode === 'saved' &&
                                                    selectedAddressId === address.id;
                                                return (
                                                    <label
                                                        key={address.id}
                                                        className={`flex cursor-pointer items-start gap-3 rounded-2xl border p-4 transition-colors ${
                                                            selected
                                                                ? 'border-primary bg-primary/5 ring-1 ring-primary/30'
                                                                : 'border-[#e7d5b5] bg-white hover:border-primary/40'
                                                        }`}>
                                                        <input
                                                            type="radio"
                                                            name="delivery-address"
                                                            className="mt-1 h-4 w-4 accent-primary"
                                                            checked={selected}
                                                            onChange={() => {
                                                                setAddressMode('saved');
                                                                setSelectedAddressId(address.id);
                                                                setError('');
                                                            }}
                                                        />
                                                        <span className="min-w-0 flex-1 text-sm">
                                                            <span className="flex flex-wrap items-center gap-2 font-bold text-foreground">
                                                                {address.label || address.recipientName}
                                                                {address.isDefault && (
                                                                    <span className="rounded-full bg-[#e6f3e2] px-2 py-0.5 text-[10px] font-extrabold text-basil">
                                                                        Default
                                                                    </span>
                                                                )}
                                                            </span>
                                                            <span className="mt-0.5 block text-xs text-muted-foreground">
                                                                {address.recipientName} · {address.phone}
                                                            </span>
                                                            {formatAddressLines(address).map((line) => (
                                                                <span
                                                                    key={line}
                                                                    className="block text-xs leading-relaxed text-muted-foreground">
                                                                    {line}
                                                                </span>
                                                            ))}
                                                        </span>
                                                    </label>
                                                );
                                            })}

                                            <label
                                                className={`flex cursor-pointer items-center gap-3 rounded-2xl border p-4 transition-colors ${
                                                    addressMode === 'new'
                                                        ? 'border-primary bg-primary/5 ring-1 ring-primary/30'
                                                        : 'border-[#e7d5b5] bg-white hover:border-primary/40'
                                                }`}>
                                                <input
                                                    type="radio"
                                                    name="delivery-address"
                                                    className="h-4 w-4 accent-primary"
                                                    checked={addressMode === 'new'}
                                                    onChange={() => {
                                                        setAddressMode('new');
                                                        setShowNewAddressForm(true);
                                                        setError('');
                                                    }}
                                                />
                                                <span className="flex items-center gap-2 text-sm font-bold text-foreground">
                                                    <Plus className="h-4 w-4" aria-hidden="true" />
                                                    Deliver to a new address
                                                </span>
                                            </label>
                                        </div>
                                    )}

                                    {addressMode === 'new' && inlineAddress && !showNewAddressForm && (
                                        <div className="rounded-2xl border border-[#e7d5b5] bg-white p-4 text-sm">
                                            <div className="flex flex-wrap items-start justify-between gap-2">
                                                <div>
                                                    <p className="font-bold text-foreground">
                                                        {inlineAddress.label || inlineAddress.recipientName}
                                                    </p>
                                                    <p className="mt-0.5 text-xs text-muted-foreground">
                                                        {inlineAddress.recipientName} · {inlineAddress.phone}
                                                    </p>
                                                    {formatAddressLines(inlineAddress).map((line) => (
                                                        <p
                                                            key={line}
                                                            className="text-xs leading-relaxed text-muted-foreground">
                                                            {line}
                                                        </p>
                                                    ))}
                                                </div>
                                                <Button
                                                    type="button"
                                                    variant="outline"
                                                    size="sm"
                                                    onClick={() => setShowNewAddressForm(true)}>
                                                    Edit
                                                </Button>
                                            </div>
                                        </div>
                                    )}

                                    {addressMode === 'new' && showNewAddressForm && (
                                        <div className="rounded-2xl border border-[#e7d5b5] bg-white p-4 sm:p-5">
                                            <AddressForm
                                                submitLabel="Use This Address"
                                                onCancel={
                                                    addresses.length > 0
                                                        ? () => {
                                                              if (inlineAddress) {
                                                                  setShowNewAddressForm(false);
                                                              } else {
                                                                  setAddressMode('saved');
                                                                  setShowNewAddressForm(false);
                                                              }
                                                          }
                                                        : undefined
                                                }
                                                onSubmit={(input) => {
                                                    setInlineAddress(input);
                                                    setShowNewAddressForm(false);
                                                    setError('');
                                                }}
                                            />
                                        </div>
                                    )}
                                </div>
                            )}
                        </section>

                        <section className="rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/85 p-5 sm:p-7">
                            <h2 className="font-display text-2xl font-bold italic text-basil sm:text-3xl">
                                Order Notes
                            </h2>
                            <label htmlFor="special-instructions" className="sr-only">
                                Special instructions
                            </label>
                            <textarea
                                id="special-instructions"
                                rows={3}
                                maxLength={500}
                                value={specialInstructions}
                                onChange={(event) => setSpecialInstructions(event.target.value)}
                                placeholder="Special instructions for the kitchen or delivery (optional)"
                                className="mt-4 min-h-[100px] w-full resize-y rounded-xl border border-[#e7d5b5] bg-white px-3.5 py-3 text-sm text-foreground outline-none placeholder:text-muted-foreground/80 focus:border-primary/60 focus:ring-2 focus:ring-primary/15"
                            />
                            <p className="mt-1 text-right text-[11px] text-muted-foreground">
                                {specialInstructions.length}/500
                            </p>
                        </section>

                        <section className="rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/85 p-5 sm:p-7">
                            <div className="flex items-center gap-3">
                                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-basil/20 bg-basil/5 text-basil">
                                    <ShieldCheck className="h-5 w-5" aria-hidden="true" />
                                </span>
                                <h2 className="font-display text-2xl font-bold italic text-basil sm:text-3xl">
                                    Payment
                                </h2>
                            </div>
                            <div className="mt-4 rounded-2xl border border-[#e7d5b5] bg-[#fffcf6] p-4 text-sm">
                                <p className="flex items-center gap-2 font-bold text-foreground">
                                    <CreditCard className="h-4 w-4 text-primary" aria-hidden="true" />
                                    Pay Online
                                </p>
                                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                                    All orders are paid upfront online. Cash on delivery is not available.
                                    Payments are processed through the mock gateway for this release.
                                </p>
                            </div>
                        </section>
                    </div>

                    <aside className="h-fit rounded-[1.75rem] border border-[#e7d5b5]/80 bg-white/85 p-5 sm:p-6 lg:sticky lg:top-28">
                        <h2 className="font-display text-2xl font-bold italic text-basil sm:text-3xl">
                            Order Summary
                        </h2>

                        {cart && (
                            <>
                                <ul className="mt-5 space-y-3 border-b border-dashed border-[#e7d5b5] pb-4">
                                    {cart.items.map((item) => (
                                        <li key={item.id} className="flex items-center gap-3 text-sm">
                                            <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-[#f4e7cd]/70">
                                                <ProductImage
                                                    src={item.imageUrl}
                                                    alt={item.name}
                                                    size={44}
                                                    icon={item.categoryType}
                                                />
                                            </span>
                                            <span className="min-w-0 flex-1">
                                                <span className="block truncate font-semibold text-foreground">
                                                    {item.name}
                                                </span>
                                                <span className="text-xs text-muted-foreground">
                                                    Qty {item.quantity}
                                                    {!item.isAvailable && ' · Unavailable'}
                                                </span>
                                            </span>
                                            <span className="font-bold">
                                                {formatPaise(item.lineTotalPaise)}
                                            </span>
                                        </li>
                                    ))}
                                </ul>

                                <div className="mt-4 space-y-2.5 text-sm">
                                    <div className="flex justify-between gap-4">
                                        <span className="text-muted-foreground">
                                            Subtotal ({cart.itemCount}{' '}
                                            {cart.itemCount === 1 ? 'item' : 'items'})
                                        </span>
                                        <span className="font-bold">
                                            {formatPaise(cart.subtotalPaise)}
                                        </span>
                                    </div>
                                    <div className="flex justify-between gap-4">
                                        <span className="text-muted-foreground">Delivery Fee</span>
                                        <span className="font-bold">
                                            {cart.deliveryFeePaise === 0
                                                ? 'Free'
                                                : formatPaise(cart.deliveryFeePaise)}
                                        </span>
                                    </div>
                                    {cart.discountPaise > 0 && (
                                        <div className="flex justify-between gap-4">
                                            <span className="text-muted-foreground">Discount</span>
                                            <span className="font-bold text-basil">
                                                -{formatPaise(cart.discountPaise)}
                                            </span>
                                        </div>
                                    )}
                                    {cart.taxPaise > 0 && (
                                        <div className="flex justify-between gap-4">
                                            <span className="text-muted-foreground">Taxes</span>
                                            <span className="font-bold">
                                                {formatPaise(cart.taxPaise)}
                                            </span>
                                        </div>
                                    )}
                                </div>

                                <div className="mt-4 border-t border-dashed border-[#e7d5b5] pt-4">
                                    <div className="flex items-baseline justify-between gap-4">
                                        <span className="font-extrabold">Total Amount</span>
                                        <span className="font-display text-2xl font-extrabold text-primary sm:text-3xl">
                                            {formatPaise(cart.totalPaise)}
                                        </span>
                                    </div>
                                </div>

                                {cart.freeDeliveryThresholdPaise != null &&
                                    cart.amountToFreeDeliveryPaise > 0 && (
                                        <p className="mt-3 rounded-xl bg-[#eef1e6] px-3 py-2 text-xs font-medium text-basil">
                                            Add {formatPaise(cart.amountToFreeDeliveryPaise)} more for
                                            free delivery.
                                        </p>
                                    )}

                                {closedNotice && (
                                    <p
                                        role="status"
                                        className="mt-4 rounded-2xl border border-[#e7d5b5] bg-cream/70 px-4 py-3 text-xs font-medium text-basil">
                                        {closedNotice}
                                    </p>
                                )}

                                {blockers.length > 0 && (
                                    <div
                                        role="status"
                                        className="mt-4 space-y-1.5 rounded-2xl border border-amber-300/70 bg-amber-50 px-4 py-3 text-xs font-medium text-amber-900">
                                        {blockers.map((blocker) => (
                                            <p key={blocker} className="flex items-start gap-2">
                                                <AlertTriangle
                                                    className="mt-0.5 h-3.5 w-3.5 shrink-0"
                                                    aria-hidden="true"
                                                />
                                                <span>{blocker}</span>
                                            </p>
                                        ))}
                                    </div>
                                )}

                                {error && !pendingOrder && (
                                    <p
                                        role="alert"
                                        className="mt-4 rounded-xl border border-destructive/30 bg-red-50/60 px-3 py-2 text-xs font-semibold text-destructive">
                                        {error}
                                    </p>
                                )}

                                <form id="checkout-form" onSubmit={handlePlaceOrder} className="mt-5">
                                    <Button
                                        type="submit"
                                        disabled={!canPlaceOrder || Boolean(pendingOrder)}
                                        className="h-12 w-full bg-primary text-base font-bold shadow-[0_12px_24px_-12px_rgba(177,26,18,0.9)] hover:bg-primary/90">
                                        {submitting || paying ? (
                                            <Loader2 className="h-5 w-5 animate-spin" aria-hidden="true" />
                                        ) : (
                                            <CreditCard className="h-5 w-5" aria-hidden="true" />
                                        )}
                                        {submitting
                                            ? 'Placing Order…'
                                            : paying
                                              ? 'Processing Payment…'
                                              : `Pay ${formatPaise(cart.totalPaise)}`}
                                    </Button>
                                </form>
                                {!hasAddress && (
                                    <p className="mt-2 text-center text-xs font-medium text-primary">
                                        Choose or add a delivery address to continue.
                                    </p>
                                )}
                                <p className="mt-3 text-center text-[11px] leading-relaxed text-muted-foreground">
                                    By placing this order you agree to pay online. Your order is
                                    confirmed only after payment succeeds.
                                </p>
                            </>
                        )}
                    </aside>
                </div>
            </div>
        </div>
    );
}

export default CheckoutClient;
