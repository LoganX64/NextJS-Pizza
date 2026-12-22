import { endpoints } from '@/lib/api';
import type { OrderPaymentData } from '@/lib/api/types';
import { createUuid } from '@/lib/format';

/**
 * Runs the mock payment flow for a pending order: create/retry the payment
 * intent, then verify the mock callback. The order is only considered placed
 * after verification succeeds.
 */
export async function payPendingOrder(orderIdOrNumber: string): Promise<OrderPaymentData> {
    const intent = await endpoints.orders.createPaymentIntent(
        orderIdOrNumber,
        { provider: 'mock' },
        createUuid()
    );
    return endpoints.orders.verifyPayment(orderIdOrNumber, {
        providerOrderId: intent.providerOrderId,
        providerPaymentId: `mock_pay_${createUuid()}`,
        signature: 'mock',
    });
}
