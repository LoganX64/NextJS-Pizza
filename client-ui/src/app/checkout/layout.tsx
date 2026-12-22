import type { Metadata } from 'next';

export const metadata: Metadata = {
    title: 'Checkout',
    description: 'Choose a delivery address and pay securely for your Pizzaiolo order.',
    robots: {
        index: false,
        follow: true,
    },
};

export default function CheckoutLayout({
    children,
}: Readonly<{
    children: React.ReactNode;
}>) {
    return children;
}
