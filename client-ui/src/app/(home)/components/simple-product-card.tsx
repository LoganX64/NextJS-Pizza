'use client';

import { useState } from 'react';
import { usePathname, useRouter } from 'next/navigation';
import { ShoppingBasket } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { ProductImage } from '@/components/custom/product-image';
import { QuantityStepper } from '@/components/custom/quantity-stepper';
import { LoginRequiredError, useCart } from '@/components/providers/cart-provider';
import { useSession } from '@/components/providers/session-provider';
import type { Product } from '@/lib/api/types';
import { getErrorMessage, isApiErrorCode } from '@/lib/errors';
import { formatPaise } from '@/lib/format';

type SimpleProductCardProps = {
    product: Product;
    category: 'beverage' | 'side' | 'dessert';
};

export const SimpleProductCard = ({ product, category }: SimpleProductCardProps) => {
    const router = useRouter();
    const pathname = usePathname();
    const { cart, addItem, updateItem, refresh } = useCart();
    const { isAuthenticated } = useSession();
    const [pending, setPending] = useState(false);
    const [error, setError] = useState('');

    const cartItem = cart?.items.find(
        (item) =>
            item.productId === product.id &&
            !item.size &&
            !item.crust &&
            (item.toppings?.length ?? 0) === 0
    );
    const quantity = cartItem?.quantity ?? 0;

    const redirectToLogin = () => {
        router.push(`/login?next=${encodeURIComponent(pathname || '/')}`);
    };

    const handleError = async (err: unknown) => {
        if (err instanceof LoginRequiredError) {
            redirectToLogin();
            return;
        }
        if (isApiErrorCode(err, 'PRODUCT_UNAVAILABLE')) {
            await refresh();
        }
        setError(getErrorMessage(err, 'Unable to update your cart.'));
    };

    const handleAddToCart = async () => {
        if (!product.isAvailable) return;
        if (!isAuthenticated) {
            redirectToLogin();
            return;
        }
        setPending(true);
        setError('');
        try {
            await addItem({ productId: product.id, quantity: 1 });
        } catch (err) {
            await handleError(err);
        } finally {
            setPending(false);
        }
    };

    const handleQuantityChange = async (nextQuantity: number) => {
        if (!cartItem || pending) return;
        if (nextQuantity > 20) {
            setError('You can add up to 20 of this item.');
            return;
        }
        setPending(true);
        setError('');
        try {
            await updateItem(cartItem.id, nextQuantity);
        } catch (err) {
            await handleError(err);
        } finally {
            setPending(false);
        }
    };

    return (
        <Card className='group flex flex-col overflow-hidden rounded-xl border border-border/80 shadow-sm transition-colors duration-200 hover:border-primary/50'>
            <CardHeader className='flex items-center justify-center px-5 pb-0 pt-5'>
                <ProductImage
                    src={product.imageUrl}
                    alt={product.name}
                    size={150}
                    icon={category}
                    className='scale-110 transition-transform duration-500 group-hover:-translate-y-1.5 group-hover:scale-[1.15]'
                />
            </CardHeader>
            <CardContent className='px-5 pb-0 pt-4'>
                <h2 className='text-xl font-bold leading-snug'>{product.name}</h2>
                <p className='mt-1.5 min-h-[40px] line-clamp-2 text-sm leading-snug text-muted-foreground'>
                    {product.description}
                </p>
                {!product.isAvailable && (
                    <p className='mt-2 text-xs font-semibold text-destructive'>Currently unavailable</p>
                )}
            </CardContent>
            <CardFooter className='mt-auto flex items-center justify-between px-5 pb-5 pt-4'>
                <p>
                    <span className='font-bold'>{formatPaise(product.basePricePaise)}</span>
                </p>
                {quantity > 0 && product.isAvailable ? (
                    <div className={pending ? 'pointer-events-none opacity-60' : undefined}>
                        <QuantityStepper
                            quantity={quantity}
                            onDecrease={() => handleQuantityChange(quantity - 1)}
                            onIncrease={() => handleQuantityChange(quantity + 1)}
                            decreaseLabel={`Decrease ${product.name} quantity`}
                            increaseLabel={`Increase ${product.name} quantity`}
                        />
                    </div>
                ) : (
                    <Button
                        onClick={handleAddToCart}
                        disabled={!product.isAvailable || pending}
                        className='rounded-full px-5 bg-primary text-primary-foreground hover:bg-primary/90 font-semibold'>
                        <ShoppingBasket />
                        <span>{product.isAvailable ? (pending ? 'Adding…' : 'Add') : 'Unavailable'}</span>
                    </Button>
                )}
            </CardFooter>
            {error && (
                <p role='alert' className='px-5 pb-4 text-xs font-medium text-destructive'>
                    {error}
                </p>
            )}
        </Card>
    );
};
