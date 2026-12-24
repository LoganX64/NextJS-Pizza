'use client';

import { useState } from 'react';
import { useRouter } from 'next/navigation';
import { Ban, CreditCard, Loader2, RotateCcw } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { useCart } from '@/components/providers/cart-provider';
import { endpoints } from '@/lib/api';
import type { Order } from '@/lib/api/types';
import { getErrorMessage, isApiErrorCode } from '@/lib/errors';
import { isCancellableStatus } from '@/lib/order-status';
import { payPendingOrder } from '@/lib/payments';

type OrderActionButtonsProps = {
    order: Pick<Order, 'id' | 'orderNumber' | 'status'>;
    onUpdated: () => void | Promise<void>;
    showReorder?: boolean;
    showCancel?: boolean;
    className?: string;
    buttonClassName?: string;
};

/** Pay, cancel and reorder actions shared by tracking, history and detail views. */
export function OrderActionButtons({
    order,
    onUpdated,
    showReorder = false,
    showCancel = true,
    className = '',
    buttonClassName = '',
}: OrderActionButtonsProps) {
    const router = useRouter();
    const { applyCart, refresh: refreshCart } = useCart();
    const [paying, setPaying] = useState(false);
    const [reordering, setReordering] = useState(false);
    const [error, setError] = useState('');
    const [cancelOpen, setCancelOpen] = useState(false);
    const [reason, setReason] = useState('');
    const [cancelling, setCancelling] = useState(false);
    const [cancelError, setCancelError] = useState('');

    const canPay = order.status === 'pending_payment';
    const canCancel = showCancel && isCancellableStatus(order.status);

    const handlePay = async () => {
        if (paying) return;
        setPaying(true);
        setError('');
        try {
            await payPendingOrder(order.id);
            await refreshCart();
            await onUpdated();
        } catch (err) {
            setError(getErrorMessage(err, 'Payment could not be completed. Please try again.'));
        } finally {
            setPaying(false);
        }
    };

    const handleCancel = async () => {
        if (cancelling) return;
        setCancelling(true);
        setCancelError('');
        try {
            await endpoints.orders.cancel(order.id, { reason: reason.trim() || null });
            setCancelOpen(false);
            setReason('');
            await onUpdated();
        } catch (err) {
            setCancelError(
                isApiErrorCode(err, 'INVALID_STATE')
                    ? 'This order can no longer be cancelled because preparation has started.'
                    : getErrorMessage(err, 'Unable to cancel this order. Please try again.')
            );
        } finally {
            setCancelling(false);
        }
    };

    const handleReorder = async () => {
        if (reordering) return;
        setReordering(true);
        setError('');
        try {
            const cart = await endpoints.orders.reorder(order.id);
            applyCart(cart);
            router.push('/cart');
        } catch (err) {
            setError(
                getErrorMessage(
                    err,
                    'None of the items from this order are available right now. Please browse the menu.'
                )
            );
        } finally {
            setReordering(false);
        }
    };

    const hasButtons = canPay || canCancel || showReorder;

    return (
        <div className={className}>
            {hasButtons && (
                <div className="flex flex-wrap items-center gap-2">
                    {canPay && (
                        <Button
                            type="button"
                            size="sm"
                            onClick={() => void handlePay()}
                            disabled={paying}
                            className={`h-auto rounded-full px-4 py-2 text-xs font-bold ${buttonClassName}`}>
                            {paying ? (
                                <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                            ) : (
                                <CreditCard className="h-3.5 w-3.5" aria-hidden="true" />
                            )}
                            {paying ? 'Paying…' : 'Pay Now'}
                        </Button>
                    )}
                    {canCancel && (
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            onClick={() => {
                                setCancelError('');
                                setCancelOpen(true);
                            }}
                            disabled={cancelling}
                            className={`h-auto rounded-full border-primary/50 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5 ${buttonClassName}`}>
                            <Ban className="h-3.5 w-3.5" aria-hidden="true" />
                            Cancel
                        </Button>
                    )}
                    {showReorder && (
                        <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            onClick={() => void handleReorder()}
                            disabled={reordering}
                            className={`h-auto rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5 ${buttonClassName}`}>
                            {reordering ? (
                                <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                            ) : (
                                <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                            )}
                            {reordering ? 'Adding…' : 'Reorder'}
                        </Button>
                    )}
                </div>
            )}

            {error && (
                <p role="alert" className="mt-1.5 max-w-xs text-xs font-medium text-destructive">
                    {error}
                </p>
            )}

            <Dialog
                open={cancelOpen}
                onOpenChange={(open) => {
                    if (!cancelling) setCancelOpen(open);
                }}>
                <DialogContent className="max-w-md rounded-2xl border-[#e7d5b5] bg-[#fffdf9]">
                    <DialogHeader>
                        <DialogTitle className="font-display text-2xl font-bold italic text-basil">
                            Cancel Order #{order.orderNumber}?
                        </DialogTitle>
                        <DialogDescription className="text-sm text-muted-foreground">
                            Paid orders are refunded immediately to the original payment method. This
                            cannot be undone.
                        </DialogDescription>
                    </DialogHeader>

                    <label htmlFor="cancel-reason" className="text-xs font-semibold text-foreground/80">
                        Reason (optional)
                    </label>
                    <textarea
                        id="cancel-reason"
                        rows={3}
                        value={reason}
                        onChange={(event) => setReason(event.target.value)}
                        placeholder="Let us know why you're cancelling"
                        className="w-full resize-y rounded-xl border border-[#e7d5b5] bg-white px-3 py-2 text-sm outline-none focus:border-primary/60 focus:ring-2 focus:ring-primary/15"
                    />

                    {cancelError && (
                        <p role="alert" className="text-xs font-semibold text-destructive">
                            {cancelError}
                        </p>
                    )}

                    <DialogFooter className="gap-2">
                        <Button
                            type="button"
                            variant="outline"
                            onClick={() => setCancelOpen(false)}
                            disabled={cancelling}>
                            Keep Order
                        </Button>
                        <Button
                            type="button"
                            onClick={() => void handleCancel()}
                            disabled={cancelling}
                            className="bg-primary text-primary-foreground hover:bg-primary/90">
                            {cancelling ? 'Cancelling…' : 'Cancel Order'}
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    );
}

export default OrderActionButtons;
