'use client';

import { useCallback, useEffect, useState } from 'react';
import Image from 'next/image';
import Link from 'next/link';
import {
    ArrowRight,
    Check,
    ChevronLeft,
    ChevronRight,
    ClipboardList,
    Clock,
    XCircle,
} from 'lucide-react';

import { Button } from '@/components/ui/button';
import { OrderActionButtons } from '@/components/account/order-actions';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { endpoints } from '@/lib/api';
import type { OrderListQuery, OrderSummary, PageMeta } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';
import { formatDateTime, formatPaise } from '@/lib/format';
import { getOrderStatusLabel } from '@/lib/order-status';
import { cn } from '@/lib/utils';

type StatusFilter = NonNullable<OrderListQuery['status']>;

const FILTERS: { value: StatusFilter; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'active', label: 'Active' },
    { value: 'delivered', label: 'Delivered' },
    { value: 'cancelled', label: 'Cancelled' },
];

const PAGE_LIMIT = 5;

function statusBadgeClass(status: OrderSummary['status']) {
    switch (status) {
        case 'delivered':
            return 'bg-[#e6f3e2] text-basil';
        case 'cancelled':
            return 'bg-[#fbe4e0] text-primary';
        case 'pending_payment':
            return 'bg-amber-100 text-amber-900';
        default:
            return 'bg-[#fbe4e0] text-primary';
    }
}

const OrderRow = ({
    order,
    timeZone,
    onUpdated,
}: {
    order: OrderSummary;
    timeZone: string;
    onUpdated: () => void;
}) => {
    const statusLabel = getOrderStatusLabel(order.status);
    const dateLabel = order.deliveredAt
        ? `Delivered on: ${formatDateTime(order.deliveredAt, { timeZone })}`
        : order.placedAt
          ? `Placed on: ${formatDateTime(order.placedAt, { timeZone })}`
          : `Created on: ${formatDateTime(order.createdAt, { timeZone })}`;

    return (
        <li className="grid gap-4 rounded-[18px] border border-[#e7d5b5]/80 bg-white/90 p-4 shadow-sm sm:grid-cols-[110px_minmax(0,1fr)] lg:grid-cols-[120px_minmax(0,1.35fr)_minmax(0,0.9fr)_auto] lg:items-center lg:gap-5">
            <div className="relative flex h-24 w-full items-center justify-center overflow-hidden rounded-xl bg-[#2b1a12] sm:h-[86px]">
                {order.primaryImageUrl ? (
                    <Image
                        src={order.primaryImageUrl}
                        alt=""
                        fill
                        unoptimized={/^https?:\/\//i.test(order.primaryImageUrl)}
                        sizes="120px"
                        className="scale-110 object-cover"
                    />
                ) : (
                    <ClipboardList className="h-8 w-8 text-amber-200" aria-hidden="true" />
                )}
            </div>

            <div className="min-w-0">
                <p className="text-sm font-bold text-foreground sm:text-base">
                    Order <span className="font-extrabold">#{order.orderNumber}</span>
                </p>
                <p className="mt-0.5 text-xs text-muted-foreground">{dateLabel}</p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                    {order.itemsPreview.map((item, index) => (
                        <span
                            key={`${item}-${index}`}
                            className="rounded-full bg-[#f0ece2] px-2.5 py-1 text-[11px] font-semibold text-foreground/80">
                            {item}
                        </span>
                    ))}
                    {(order.extraCount ?? 0) > 0 && (
                        <span className="rounded-full bg-[#f0ece2] px-2.5 py-1 text-[11px] font-semibold text-foreground/80">
                            +{order.extraCount} more
                        </span>
                    )}
                </div>
            </div>

            <div className="lg:px-2">
                <span
                    className={cn(
                        'inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-extrabold',
                        statusBadgeClass(order.status)
                    )}>
                    {order.status === 'delivered' ? (
                        <Check className="h-3.5 w-3.5" aria-hidden="true" />
                    ) : order.status === 'cancelled' ? (
                        <XCircle className="h-3.5 w-3.5" aria-hidden="true" />
                    ) : (
                        <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                    )}
                    {statusLabel}
                </span>
                <p className="mt-1.5 text-[11px] text-muted-foreground">
                    {order.itemCount} {order.itemCount === 1 ? 'item' : 'items'} · Payment{' '}
                    {order.paymentStatus}
                </p>
            </div>

            <div className="flex flex-col gap-3 lg:items-end">
                <div className="text-lg font-extrabold text-foreground">
                    {formatPaise(order.totalPaise)}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                    <OrderActionButtons
                        order={order}
                        onUpdated={onUpdated}
                        showReorder
                        buttonClassName="px-3"
                    />
                    <Button
                        asChild
                        variant="outline"
                        size="sm"
                        className="h-auto rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5">
                        <Link href={`/orders/${encodeURIComponent(order.orderNumber)}`}>
                            View Details
                            <ArrowRight className="h-4 w-4" aria-hidden="true" />
                        </Link>
                    </Button>
                </div>
            </div>
        </li>
    );
};

const OrderHistory = () => {
    const { config } = useSiteConfig();
    const timeZone = config.restaurant.timezone;
    const [filter, setFilter] = useState<StatusFilter>('all');
    const [page, setPage] = useState(1);
    const [orders, setOrders] = useState<OrderSummary[]>([]);
    const [meta, setMeta] = useState<PageMeta | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [reloadKey, setReloadKey] = useState(0);

    useEffect(() => {
        let cancelled = false;
        setLoading(true);
        setError('');
        endpoints.orders
            .list({ status: filter, page, limit: PAGE_LIMIT })
            .then((response) => {
                if (cancelled) return;
                setOrders(response.data ?? []);
                setMeta(response.meta ?? null);
            })
            .catch((err) => {
                if (cancelled) return;
                setOrders([]);
                setError(getErrorMessage(err, 'Unable to load your orders.'));
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });

        return () => {
            cancelled = true;
        };
    }, [filter, page, reloadKey]);

    const refresh = useCallback(() => {
        setReloadKey((key) => key + 1);
    }, []);

    const changeFilter = (next: StatusFilter) => {
        setFilter(next);
        setPage(1);
    };

    const totalPages = meta?.totalPages ?? 1;

    return (
        <section className="mt-8">
            <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-3">
                    <ClipboardList className="h-6 w-6 text-basil sm:h-7 sm:w-7" aria-hidden="true" />
                    <h2 className="font-display text-2xl font-bold italic text-foreground sm:text-3xl">
                        Order History
                    </h2>
                </div>
                <div className="flex flex-wrap gap-2" role="tablist" aria-label="Filter orders">
                    {FILTERS.map((option) => {
                        const active = filter === option.value;
                        return (
                            <button
                                key={option.value}
                                type="button"
                                role="tab"
                                aria-selected={active}
                                onClick={() => changeFilter(option.value)}
                                className={cn(
                                    'rounded-full border px-3.5 py-1.5 text-xs font-bold transition-colors',
                                    active
                                        ? 'border-primary bg-primary text-primary-foreground'
                                        : 'border-[#e7d5b5] bg-white text-foreground hover:border-primary/50 hover:text-primary'
                                )}>
                                {option.label}
                            </button>
                        );
                    })}
                </div>
            </div>

            {loading ? (
                <div className="mt-4 space-y-3" aria-busy="true">
                    {Array.from({ length: 3 }).map((_, index) => (
                        <div
                            key={index}
                            className="h-[140px] animate-pulse rounded-[18px] border border-[#e7d5b5]/60 bg-white/70"
                        />
                    ))}
                </div>
            ) : error ? (
                <div
                    role="alert"
                    className="mt-4 rounded-[18px] border border-destructive/30 bg-white/85 p-8 text-center">
                    <p className="text-sm font-medium text-destructive">{error}</p>
                    <Button type="button" variant="outline" size="sm" className="mt-3" onClick={refresh}>
                        Try again
                    </Button>
                </div>
            ) : orders.length === 0 ? (
                <div className="mt-4 rounded-[18px] border border-dashed border-[#e7d5b5] bg-white/70 p-10 text-center">
                    <ClipboardList className="mx-auto h-10 w-10 text-basil/70" aria-hidden="true" />
                    <p className="mt-3 text-sm font-semibold text-foreground">No orders yet</p>
                    <p className="mt-1 text-xs text-muted-foreground">
                        {filter === 'all'
                            ? 'Your placed orders will appear here.'
                            : 'No orders match this filter.'}
                    </p>
                    {filter === 'all' && (
                        <Button asChild className="mt-4" size="sm">
                            <Link href="/#menu">Browse the menu</Link>
                        </Button>
                    )}
                </div>
            ) : (
                <>
                    <ul className="mt-4 space-y-3">
                        {orders.map((order) => (
                            <OrderRow
                                key={order.id}
                                order={order}
                                timeZone={timeZone}
                                onUpdated={refresh}
                            />
                        ))}
                    </ul>

                    {meta && totalPages > 1 && (
                        <div className="mt-5 flex flex-wrap items-center justify-between gap-3">
                            <p className="text-xs text-muted-foreground">
                                Page {meta.page} of {meta.totalPages} · {meta.total}{' '}
                                {meta.total === 1 ? 'order' : 'orders'}
                            </p>
                            <div className="flex items-center gap-2">
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    disabled={page <= 1}
                                    onClick={() => setPage((current) => Math.max(1, current - 1))}>
                                    <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                                    Previous
                                </Button>
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    disabled={page >= totalPages}
                                    onClick={() =>
                                        setPage((current) => Math.min(totalPages, current + 1))
                                    }>
                                    Next
                                    <ChevronRight className="h-4 w-4" aria-hidden="true" />
                                </Button>
                            </div>
                        </div>
                    )}
                </>
            )}
        </section>
    );
};

export default OrderHistory;
