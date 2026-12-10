import type { Metadata } from 'next';

export const metadata: Metadata = {
  title: 'Your Cart',
  description:
    'Review your customized pizzas and chilled beverages, update quantities, and prepare your order.',
  robots: {
    index: false,
    follow: true,
  },
};

export default function CartLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return children;
}
