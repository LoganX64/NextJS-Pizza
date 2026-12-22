import type { OrderStatus } from './api/types';

export const ORDER_STATUS_LABELS: Record<OrderStatus, string> = {
    pending_payment: 'Pending Payment',
    placed: 'Order Placed',
    confirmed: 'Confirmed',
    preparing: 'Preparing',
    out_for_delivery: 'On the Way',
    delivered: 'Delivered',
    cancelled: 'Cancelled',
};

export function getOrderStatusLabel(status: OrderStatus): string {
    return ORDER_STATUS_LABELS[status] ?? status;
}

/** Cancellation is allowed before preparation starts. */
export function isCancellableStatus(status: OrderStatus): boolean {
    return status === 'pending_payment' || status === 'placed' || status === 'confirmed';
}

export function isOrderActiveStatus(status: OrderStatus): boolean {
    return (
        status === 'pending_payment' ||
        status === 'placed' ||
        status === 'confirmed' ||
        status === 'preparing' ||
        status === 'out_for_delivery'
    );
}
