'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import {
    ArrowLeft,
    Check,
    ClipboardList,
    CreditCard,
    History,
    MapPin,
    Package,
    Receipt,
    RefreshCw,
} from 'lucide-react';

import { Button } from '@/components/ui/button';
import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import { OrderActionButtons } from '@/components/account/order-actions';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { endpoints } from '@/lib/api';
import type { Order, Payment, Tracking, TrackingStep } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';
import { formatDateTime, formatPaise, formatTime } from '@/lib/format';
import { getOrderStatusLabel } from '@/lib/order-status';
import { cn } from '@/lib/utils';

const capitalize = (value: string) => value.charAt(0).toUpperCase() + value.slice(1);

const PAYMENT_STATUS_LABELS: Record<string, string> = {
    created: 'Created',
    authorized: 'Authorized',
    captured: 'Captured',
    failed: 'Failed',
    refunded: 'Refunded',
    partially_refunded: 'Partially refunded',
};

type OrderDetailProps = {
    idOrNumber: string;
};

export function OrderDetail({ idOrNumber }: OrderDetailProps) {
    const { config } = useSiteConfig();
    const timeZone = config.restaurant.timezone;

    const [order, setOrder] = useState<Order | null>(null);
    const [tracking, setTracking] = useState<Tracking | null>(null);
    const [payments, setPayments] = useState<Payment[]>([]);
    const [loading, setLoading] = useState(true);
    const [refreshing, setRefreshing] = useState(false);
    const [error, setError] = useState('');
    const [reloadKey, setReloadKey] = useState(0);

    useEffect(() => {
        let cancelled = false;
        setLoading(true);
        setError('');
        Promise.allSettled([
            endpoints.orders.get(idOrNumber),
            endpoints.orders.tracking(idOrNumber),
            endpoints.orders.listPayments(idOrNumber),
        ])
            .then(([orderResult, trackingResult, paymentsResult]) => {
                if (cancelled) return;
                if (orderResult.status === 'rejected') {
                    setOrder(null);
                    setError(
                        getErrorMessage(
                            orderResult.reason,
                            'Unable to load this order. It may not exist or may belong to another account.'
                        )
                    );
                    return;
                }
                setOrder(orderResult.value);
                setTracking(trackingResult.status === 'fulfilled' ? trackingResult.value : null);
                setPayments(
                    paymentsResult.status === 'fulfilled' ? paymentsResult.value.data ?? [] : []
                );
            })
            .finally(() => {
                if (!cancelled) {
                    setLoading(false);
                    setRefreshing(false);
                }
            });

        return () => {
            cancelled = true;
        };
    }, [idOrNumber, reloadKey]);

    const refresh = useCallback(() => {
        setRefreshing(true);
        setReloadKey((key) => key + 1);
    }, []);

    if (loading && !order) {
        return (
            <div className="space-y-6" aria-busy="true">
                <div className="h-36 animate-pulse rounded-[22px] border border-[#e7d5b5]/70 bg-white/70" />
                <div className="grid gap-6 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]">
                    <div className="h-80 animate-pulse rounded-[22px] border border-[#e7d5b5]/70 bg-white/70" />
                    <div className="h-80 animate-pulse rounded-[22px] border border-[#e7d5b5]/70 bg-white/70" />
                </div>
            </div>
        );
    }

    if (error && !order) {
        return (
            <div className="rounded-[22px] border border-destructive/30 bg-white/90 p-8 text-center">
                <p className="text-sm font-medium text-destructive">{error}</p>
                <div className="mt-4 flex flex-wrap justify-center gap-2">
                    <Button type="button" variant="outline" onClick={refresh}>
                        Try again
                    </Button>
                    <Button asChild>
                        <Link href="/orders">Back to My Orders</Link>
                    </Button>
                </div>
            </div>
        );
    }

    if (!order) return null;

    const steps: TrackingStep[] = tracking?.steps ?? order.trackingSteps ?? [];
    const statusLabel = tracking?.statusLabel ?? getOrderStatusLabel(order.status);
    const estimatedDeliveryAt = tracking?.estimatedDeliveryAt ?? order.estimatedDeliveryAt;
    const history = order.statusHistory ?? tracking?.history ?? [];
    const addressLines = [
        order.address.line1,
        order.address.line2,
        `${order.address.city}, ${order.address.state} ${order.address.postalCode}`,
    ].filter(Boolean);

    return (
        <div className="space-y-6">
            <Link
                href="/orders"
                className="inline-flex items-center gap-2 text-sm font-extrabold text-basil transition-colors hover:text-primary">
                <ArrowLeft className="h-4 w-4" aria-hidden="true" />
                Back to My Orders
            </Link>

            {error && (
                <p
                    role="alert"
                    className="rounded-xl border border-destructive/30 bg-red-50/60 px-4 py-3 text-xs font-semibold text-destructive">
                    {error}
                </p>
            )}

            <section className="relative overflow-hidden rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                <div
                    aria-hidden="true"
                    className="absolute inset-x-0 top-0 h-[3px] bg-gradient-to-r from-basil via-white to-primary"
                />
                <div className="flex flex-wrap items-start justify-between gap-4">
                    <div>
                        <p className="text-xs font-extrabold uppercase tracking-wide text-basil">
                            Order Details
                        </p>
                        <h2 className="mt-1 font-display text-2xl font-bold text-foreground sm:text-3xl">
                            #{order.orderNumber}
                        </h2>
                        <div className="mt-2 flex flex-wrap items-center gap-2">
                            <span className="inline-flex items-center rounded-full bg-[#fbe4e0] px-3 py-1 text-xs font-extrabold text-primary">
                                {statusLabel}
                            </span>
                            <span className="rounded-full bg-[#f0ece2] px-3 py-1 text-xs font-semibold text-foreground/80">
                                Payment: {order.paymentStatus}
                            </span>
                        </div>
                        <p className="mt-2 text-xs text-muted-foreground">
                            {order.placedAt
                                ? `Placed on ${formatDateTime(order.placedAt, { timeZone })}`
                                : `Created on ${formatDateTime(order.createdAt, { timeZone })}`}
                            {estimatedDeliveryAt
                                ? ` · Estimated delivery ${formatDateTime(estimatedDeliveryAt, {
                                      timeZone,
                                  })}`
                                : ''}
                        </p>
                    </div>
                    <div className="flex flex-col items-start gap-2 sm:items-end">
                        <button
                            type="button"
                            onClick={refresh}
                            disabled={refreshing}
                            className="inline-flex items-center gap-1.5 text-xs font-semibold text-muted-foreground transition-colors hover:text-primary disabled:opacity-60">
                            <RefreshCw
                                className={cn('h-3.5 w-3.5', refreshing && 'animate-spin')}
                                aria-hidden="true"
                            />
                            {refreshing ? 'Refreshing…' : 'Refresh'}
                        </button>
                        <OrderActionButtons
                            order={order}
                            onUpdated={refresh}
                            showReorder
                            className="sm:items-end"
                        />
                    </div>
                </div>

                {order.status === 'pending_payment' && (
                    <p className="mt-4 rounded-xl border border-amber-300 bg-amber-50 px-4 py-3 text-xs font-medium text-amber-900">
                        Payment is pending for this order. Pay now to confirm it — your order is not
                        sent to the kitchen until payment succeeds.
                    </p>
                )}
                {order.status === 'cancelled' && (
                    <p className="mt-4 rounded-xl border border-primary/20 bg-[#fbe4e0] px-4 py-3 text-xs font-medium text-primary">
                        This order was cancelled
                        {order.cancelledAt
                            ? ` on ${formatDateTime(order.cancelledAt, { timeZone })}`
                            : ''}
                        {order.cancellationReason ? ` — ${order.cancellationReason}` : '.'}
                    </p>
                )}
            </section>

            <div className="grid gap-6 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]">
                <div className="space-y-6">
                    <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                        <div className="flex items-center gap-3">
                            <MapPin className="h-5 w-5 text-basil" aria-hidden="true" />
                            <h3 className="font-display text-xl font-bold text-foreground">
                                Order Tracking
                            </h3>
                        </div>
                        {steps.length > 0 ? (
                            <ol className="mt-5 space-y-4">
                                {steps.map((step) => {
                                    const isDone = step.state === 'done';
                                    const isActive = step.state === 'active';
                                    return (
                                        <li key={step.key} className="flex items-start gap-3">
                                            <span
                                                className={cn(
                                                    'flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-white shadow-sm',
                                                    isDone && 'bg-basil',
                                                    isActive && 'bg-primary ring-4 ring-primary/15',
                                                    !isDone && !isActive && 'bg-[#b9b6ae]'
                                                )}>
                                                <Check className="h-4 w-4" aria-hidden="true" />
                                            </span>
                                            <div className="min-w-0 flex-1 pt-1">
                                                <p
                                                    className={cn(
                                                        'text-sm font-bold',
                                                        isActive
                                                            ? 'text-primary'
                                                            : isDone
                                                              ? 'text-foreground'
                                                              : 'text-muted-foreground'
                                                    )}>
                                                    {step.label}
                                                </p>
                                                {step.completedAt && (
                                                    <p className="mt-0.5 text-xs text-muted-foreground">
                                                        {formatDateTime(step.completedAt, {
                                                            timeZone,
                                                        })}{' '}
                                                        · {formatTime(step.completedAt, timeZone)}
                                                    </p>
                                                )}
                                                {isActive && (
                                                    <p className="mt-0.5 text-xs font-semibold text-primary">
                                                        In progress
                                                    </p>
                                                )}
                                            </div>
                                        </li>
                                    );
                                })}
                            </ol>
                        ) : (
                            <p className="mt-4 text-sm text-muted-foreground">
                                Tracking updates will appear here once your order is placed.
                            </p>
                        )}
                        {estimatedDeliveryAt && (
                            <p className="mt-5 rounded-xl bg-[#eef1e6] px-4 py-3 text-xs font-semibold text-basil">
                                Estimated delivery:{' '}
                                {formatDateTime(estimatedDeliveryAt, { timeZone })}
                            </p>
                        )}
                    </section>

                    <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                        <div className="flex items-center gap-3">
                            <Package className="h-5 w-5 text-basil" aria-hidden="true" />
                            <h3 className="font-display text-xl font-bold text-foreground">
                                Items ({order.items.length})
                            </h3>
                        </div>
                        <ul className="mt-4 divide-y divide-[#e7d5b5]/70">
                            {order.items.map((item) => {
                                const customization = [
                                    item.size ? capitalize(item.size) : null,
                                    item.crust ? `${capitalize(item.crust)} crust` : null,
                                    ...item.toppings.map((topping) => topping.name),
                                ]
                                    .filter(Boolean)
                                    .join(' • ');
                                return (
                                    <li
                                        key={item.id}
                                        className="flex items-start gap-4 py-4 first:pt-0 last:pb-0">
                                        <div className="flex h-20 w-20 shrink-0 items-center justify-center rounded-2xl bg-[#f4e7cd]/70">
                                            <ProductImage
                                                src={item.imageUrl}
                                                alt={item.name}
                                                size={72}
                                                icon={item.categoryType}
                                            />
                                        </div>
                                        <div className="min-w-0 flex-1">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <p className="text-sm font-extrabold text-foreground sm:text-base">
                                                    {item.name}
                                                </p>
                                                <DietaryBadge isVeg={item.isVeg ?? undefined} />
                                            </div>
                                            {customization && (
                                                <p className="mt-1 text-xs text-muted-foreground">
                                                    {customization}
                                                </p>
                                            )}
                                            <p className="mt-1 text-xs text-muted-foreground">
                                                Qty {item.quantity} × {formatPaise(item.unitPricePaise)}
                                            </p>
                                        </div>
                                        <p className="text-sm font-extrabold text-foreground">
                                            {formatPaise(item.lineTotalPaise)}
                                        </p>
                                    </li>
                                );
                            })}
                        </ul>
                    </section>

                    {history.length > 0 && (
                        <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                            <div className="flex items-center gap-3">
                                <History className="h-5 w-5 text-basil" aria-hidden="true" />
                                <h3 className="font-display text-xl font-bold text-foreground">
                                    Status History
                                </h3>
                            </div>
                            <ul className="mt-4 space-y-3">
                                {history.map((entry) => (
                                    <li
                                        key={entry.id}
                                        className="flex flex-wrap items-baseline justify-between gap-2 border-b border-dashed border-[#e7d5b5]/70 pb-3 text-sm last:border-b-0 last:pb-0">
                                        <div>
                                            <p className="font-semibold text-foreground">
                                                {getOrderStatusLabel(entry.toStatus)}
                                            </p>
                                            {entry.note && (
                                                <p className="mt-0.5 text-xs text-muted-foreground">
                                                    {entry.note}
                                                </p>
                                            )}
                                        </div>
                                        <p className="text-xs text-muted-foreground">
                                            {formatDateTime(entry.createdAt, { timeZone })}
                                        </p>
                                    </li>
                                ))}
                            </ul>
                        </section>
                    )}
                </div>

                <div className="space-y-6">
                    <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                        <div className="flex items-center gap-3">
                            <Receipt className="h-5 w-5 text-basil" aria-hidden="true" />
                            <h3 className="font-display text-xl font-bold text-foreground">
                                Bill Summary
                            </h3>
                        </div>
                        <div className="mt-4 space-y-2.5 text-sm">
                            <div className="flex justify-between gap-4">
                                <span className="text-muted-foreground">Subtotal</span>
                                <span className="font-bold">{formatPaise(order.subtotalPaise)}</span>
                            </div>
                            <div className="flex justify-between gap-4">
                                <span className="text-muted-foreground">Delivery Fee</span>
                                <span className="font-bold">
                                    {order.deliveryFeePaise === 0
                                        ? 'Free'
                                        : formatPaise(order.deliveryFeePaise)}
                                </span>
                            </div>
                            {order.discountPaise > 0 && (
                                <div className="flex justify-between gap-4">
                                    <span className="text-muted-foreground">Discount</span>
                                    <span className="font-bold text-basil">
                                        -{formatPaise(order.discountPaise)}
                                    </span>
                                </div>
                            )}
                            {order.taxPaise > 0 && (
                                <div className="flex justify-between gap-4">
                                    <span className="text-muted-foreground">Taxes</span>
                                    <span className="font-bold">{formatPaise(order.taxPaise)}</span>
                                </div>
                            )}
                            <div className="flex items-baseline justify-between gap-4 border-t border-dashed border-[#e7d5b5] pt-3">
                                <span className="font-extrabold">Total</span>
                                <span className="font-display text-2xl font-extrabold text-primary">
                                    {formatPaise(order.totalPaise)}
                                </span>
                            </div>
                        </div>
                        {order.specialInstructions && (
                            <div className="mt-4 rounded-xl bg-[#f5efe2] px-3 py-2.5 text-xs">
                                <p className="font-bold text-foreground">Special instructions</p>
                                <p className="mt-0.5 text-muted-foreground">
                                    {order.specialInstructions}
                                </p>
                            </div>
                        )}
                    </section>

                    <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                        <div className="flex items-center gap-3">
                            <MapPin className="h-5 w-5 text-basil" aria-hidden="true" />
                            <h3 className="font-display text-xl font-bold text-foreground">
                                Delivery Address
                            </h3>
                        </div>
                        <div className="mt-3 text-sm">
                            <p className="font-bold text-foreground">{order.address.recipientName}</p>
                            <p className="text-xs text-muted-foreground">{order.address.phone}</p>
                            {addressLines.map((line) => (
                                <p key={line} className="mt-0.5 text-xs text-muted-foreground">
                                    {line}
                                </p>
                            ))}
                        </div>
                    </section>

                    <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                        <div className="flex items-center gap-3">
                            <CreditCard className="h-5 w-5 text-basil" aria-hidden="true" />
                            <h3 className="font-display text-xl font-bold text-foreground">
                                Payments
                            </h3>
                        </div>
                        {payments.length === 0 ? (
                            <p className="mt-3 flex items-center gap-2 text-xs text-muted-foreground">
                                <ClipboardList className="h-4 w-4" aria-hidden="true" />
                                No payment attempts yet.
                            </p>
                        ) : (
                            <ul className="mt-3 space-y-3">
                                {payments.map((payment) => (
                                    <li
                                        key={payment.id}
                                        className="rounded-xl border border-[#e7d5b5]/70 bg-[#fffcf6] px-3 py-2.5 text-xs">
                                        <div className="flex items-center justify-between gap-2">
                                            <span className="font-bold text-foreground">
                                                {formatPaise(payment.amountPaise)}
                                            </span>
                                            <span className="rounded-full bg-[#f0ece2] px-2 py-0.5 font-semibold text-foreground/80">
                                                {PAYMENT_STATUS_LABELS[payment.status] ??
                                                    payment.status}
                                            </span>
                                        </div>
                                        <p className="mt-1 text-muted-foreground">
                                            {payment.provider}
                                            {payment.method ? ` · ${payment.method}` : ''} ·{' '}
                                            {formatDateTime(payment.createdAt, { timeZone })}
                                        </p>
                                        {payment.failureReason && (
                                            <p className="mt-1 font-medium text-destructive">
                                                {payment.failureReason}
                                            </p>
                                        )}
                                    </li>
                                ))}
                            </ul>
                        )}
                    </section>
                </div>
            </div>
        </div>
    );
}

export default OrderDetail;
