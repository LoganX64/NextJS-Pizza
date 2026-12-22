import { AuthGuard } from '@/components/auth/require-auth';
import { CheckoutClient } from './components/checkout-client';

export default function CheckoutPage() {
    return (
        <AuthGuard>
            <CheckoutClient />
        </AuthGuard>
    );
}
