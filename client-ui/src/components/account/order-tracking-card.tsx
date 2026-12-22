'use client';

import { Fragment, useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { Bike, Check, Clock, MapPin, RefreshCw } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { OrderActionButtons } from '@/components/account/order-actions';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { endpoints } from '@/lib/api';
import type { Order, Tracking, TrackingStep } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';
import { formatDateTime, formatTime } from '@/lib/format';
import { getOrderStatusLabel } from '@/lib/order-status';
import { cn } from '@/lib/utils';

const OrderTrackingCard = () => {
    const { config } = useSiteConfig();
    const timeZone = config.restaurant.timezone;
    const [order, setOrder] = useState<Order | null>(null);
    const [tracking, setTracking] = useState<Tracking | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    const load = useCallback(async () => {
        setError('');
        try {
            const active = await endpoints.orders.active();
            if (!active) {
                setOrder(null);
                setTracking(null);
                return;
            }
            setOrder(active);
            try {
                const nextTracking = await endpoints.orders.tracking(active.orderNumber);
                setTracking(nextTracking);
            } catch {
                setTracking(null);
            }
        } catch (err) {
            setError(getErrorMessage(err, 'Unable to load your current order.'));
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        let cancelled = false;
        setLoading(true);
        endpoints.orders
            .active()
            .then(async (active) => {
                if (cancelled) return;
                if (!active) {
                    setOrder(null);
                    setTracking(null);
                    return;
                }
                setOrder(active);
                try {
                    const nextTracking = await endpoints.orders.tracking(active.orderNumber);
                    if (!cancelled) setTracking(nextTracking);
                } catch {
                    if (!cancelled) setTracking(null);
                }
            })
            .catch((err) => {
                if (cancelled) return;
                setError(getErrorMessage(err, 'Unable to load your current order.'));
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });

        return () => {
            cancelled = true;
        };
    }, []);

    const refresh = () => {
        void load();
    };

    if (loading) {
        return (
            <section className="relative overflow-hidden rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                <div
                    aria-hidden="true"
                    className="absolute inset-x-0 top-0 h-[3px] bg-gradient-to-r from-basil via-white to-primary"
                />
                <span className="inline-block rounded-full bg-[#e6f3e2] px-3 py-1 text-xs font-extrabold text-basil">
                    Your Current Order
                </span>
                <div className="mt-4 space-y-3" aria-busy="true">
                    <div className="h-6 w-48 animate-pulse rounded bg-muted" />
                    <div className="h-4 w-32 animate-pulse rounded bg-muted" />
                    <div className="h-10 w-full animate-pulse rounded-full bg-muted" />
                </div>
            </section>
        );
    }

    if (error) {
        return (
            <section className="relative overflow-hidden rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                <span className="inline-block rounded-full bg-[#e6f3e2] px-3 py-1 text-xs font-extrabold text-basil">
                    Your Current Order
                </span>
                <div role="alert" className="mt-4 text-sm text-destructive">
                    {error}
                </div>
                <Button type="button" variant="outline" size="sm" className="mt-3" onClick={refresh}>
                    Try again
                </Button>
            </section>
        );
    }

    if (!order) {
        return (
            <section className="relative overflow-hidden rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
                <div
                    aria-hidden="true"
                    className="absolute inset-x-0 top-0 h-[3px] bg-gradient-to-r from-basil via-white to-primary"
                />
                <span className="inline-block rounded-full bg-[#e6f3e2] px-3 py-1 text-xs font-extrabold text-basil">
                    Your Current Order
                </span>
                <div className="mt-4 flex flex-wrap items-center justify-between gap-4">
                    <div>
                        <h2 className="font-display text-xl font-bold leading-tight text-foreground sm:text-2xl">
                            No active order right now
                        </h2>
                        <p className="mt-1 text-xs text-muted-foreground sm:text-sm">
                            When you place an order, you can follow its progress here.
                        </p>
                    </div>
                    <Button asChild size="sm" className="rounded-full px-5">
                        <Link href="/#menu">Order Now</Link>
                    </Button>
                </div>
            </section>
        );
    }

    const steps: TrackingStep[] =
        tracking?.steps ?? order.trackingSteps ?? [];
    const activeIndex = steps.findIndex((step) => step.state === 'active');
    const statusLabel = tracking?.statusLabel ?? getOrderStatusLabel(order.status);
    const estimatedDeliveryAt = tracking?.estimatedDeliveryAt ?? order.estimatedDeliveryAt;
    const placedOn = formatDateTime(order.placedAt ?? order.createdAt, { timeZone });

    return (
        <section className="relative overflow-hidden rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
            <div
                aria-hidden="true"
                className="absolute inset-x-0 top-0 h-[3px] bg-gradient-to-r from-basil via-white to-primary"
            />
            <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="inline-block rounded-full bg-[#e6f3e2] px-3 py-1 text-xs font-extrabold text-basil">
                    Your Current Order
                </span>
                <button
                    type="button"
                    onClick={refresh}
                    className="inline-flex items-center gap-1.5 text-xs font-semibold text-muted-foreground transition-colors hover:text-primary">
                    <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                    Refresh
                </button>
            </div>

            <div className="mt-4 grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.45fr)_minmax(0,0.95fr)] lg:items-center lg:gap-5">
                <div>
                    <h2 className="font-display text-xl font-bold leading-tight text-foreground sm:text-2xl">
                        Order{' '}
                        <span className="font-manrope text-[0.95em] font-extrabold">
                            #{order.orderNumber}
                        </span>
                    </h2>
                    <p className="mt-1 text-xs text-muted-foreground sm:text-sm">
                        {order.placedAt ? 'Placed on' : 'Created on'}: {placedOn}
                    </p>
                    <span className="mt-3 inline-flex items-center gap-1.5 rounded-full bg-[#fbe4e0] px-3 py-1.5 text-xs font-extrabold text-primary">
                        <Bike className="h-4 w-4" aria-hidden="true" />
                        {statusLabel}
                    </span>
                    {order.status === 'pending_payment' && (
                        <p className="mt-2 text-xs font-medium text-primary">
                            Complete payment to confirm your order.
                        </p>
                    )}
                </div>

                <div className="flex items-start justify-center">
                    {steps.map((step, index) => {
                        const isDone = step.state === 'done';
                        const isActive = step.state === 'active';
                        const lineComplete = index < activeIndex;

                        return (
                            <Fragment key={step.key}>
                                <div className="flex min-w-0 flex-1 flex-col items-center gap-2">
                                    <span
                                        className={cn(
                                            'flex h-9 w-9 items-center justify-center rounded-full text-white shadow-sm sm:h-10 sm:w-10',
                                            isDone && 'bg-basil',
                                            isActive && 'bg-primary ring-4 ring-primary/15',
                                            !isDone && !isActive && 'bg-[#b9b6ae]'
                                        )}>
                                        {isActive ? (
                                            <Bike className="h-5 w-5" aria-hidden="true" />
                                        ) : (
                                            <Check className="h-5 w-5" aria-hidden="true" />
                                        )}
                                    </span>
                                    <span
                                        className={cn(
                                            'text-center text-[10px] font-semibold leading-tight sm:text-[11px]',
                                            isActive
                                                ? 'font-extrabold text-foreground'
                                                : isDone
                                                  ? 'text-foreground/80'
                                                  : 'text-muted-foreground'
                                        )}>
                                        {step.label}
                                    </span>
                                    {isDone && step.completedAt && (
                                        <span className="text-center text-[9px] text-muted-foreground">
                                            {formatTime(step.completedAt, timeZone)}
                                        </span>
                                    )}
                                </div>
                                {index < steps.length - 1 && (
                                    <span
                                        aria-hidden="true"
                                        className={cn(
                                            'mt-[18px] h-[3px] min-w-2 flex-1 rounded-full sm:mt-5',
                                            lineComplete ? 'bg-basil' : 'bg-[#d9d5cc]'
                                        )}
                                    />
                                )}
                            </Fragment>
                        );
                    })}
                </div>

                <div className="flex flex-col items-start gap-3 border-t border-[#e7d5b5]/70 pt-5 lg:items-center lg:border-l lg:border-t-0 lg:pl-6 lg:pt-0">
                    <div className="lg:text-center">
                        <div className="flex items-center gap-2 lg:justify-center">
                            <Clock className="h-5 w-5 text-foreground" aria-hidden="true" />
                            <span className="text-xs font-semibold text-muted-foreground sm:text-sm">
                                Estimated Delivery
                            </span>
                        </div>
                        <p className="mt-1 font-display text-2xl font-bold italic text-basil sm:text-3xl">
                            {estimatedDeliveryAt
                                ? formatTime(estimatedDeliveryAt, timeZone)
                                : order.status === 'pending_payment'
                                  ? 'After payment'
                                  : '—'}
                        </p>
                        {estimatedDeliveryAt && (
                            <p className="mt-0.5 text-[11px] text-muted-foreground">
                                {formatDateTime(estimatedDeliveryAt, { timeZone })}
                            </p>
                        )}
                    </div>

                    <OrderActionButtons
                        order={order}
                        onUpdated={refresh}
                        className="flex flex-col items-start lg:items-center"
                    />

                    <Button
                        asChild
                        variant="outline"
                        size="sm"
                        className="h-auto rounded-full border-primary/60 px-5 py-2 text-xs font-bold text-primary hover:bg-primary/5 sm:text-sm">
                        <Link href={`/orders/${encodeURIComponent(order.orderNumber)}`}>
                            <MapPin className="h-4 w-4" aria-hidden="true" />
                            Track Order
                        </Link>
                    </Button>
                </div>
            </div>
        </section>
    );
};

export default OrderTrackingCard;
