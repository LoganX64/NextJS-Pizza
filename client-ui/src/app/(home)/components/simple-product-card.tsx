'use client';

import { useEffect, useState } from 'react';
import { ShoppingBasket } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { ProductImage } from '@/components/custom/product-image';
import { QuantityStepper } from '@/components/custom/quantity-stepper';
import {
    CART_UPDATED_EVENT,
    addToCart,
    getCart,
    updateCartItemQuantity,
    type CartCategory,
} from '@/lib/cart';
import type { Product } from './ProductCard';

type SimpleProductCardProps = {
    product: Product;
    category: Exclude<CartCategory, 'pizza'>;
};

export const SimpleProductCard = ({ product, category }: SimpleProductCardProps) => {
    const [quantity, setQuantity] = useState(0);

    useEffect(() => {
        const syncQuantity = () => {
            const cartItem = getCart().find((item) => item.id === product.id);
            setQuantity(cartItem?.quantity ?? 0);
        };

        syncQuantity();
        window.addEventListener(CART_UPDATED_EVENT, syncQuantity);
        window.addEventListener('storage', syncQuantity);

        return () => {
            window.removeEventListener(CART_UPDATED_EVENT, syncQuantity);
            window.removeEventListener('storage', syncQuantity);
        };
    }, [product.id]);

    const handleAddToCart = () => {
        addToCart({
            id: product.id,
            productId: product.id,
            name: product.name,
            image: product.image,
            category,
            toppings: [],
            unitPrice: product.price,
        });
    };

    return (
        <Card className='group flex flex-col overflow-hidden rounded-xl border border-border/80 shadow-sm transition-colors duration-200 hover:border-primary/50'>
            <CardHeader className='flex items-center justify-center px-5 pb-0 pt-5'>
                <ProductImage
                    src={product.image}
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
            </CardContent>
            <CardFooter className='mt-auto flex items-center justify-between px-5 pb-5 pt-4'>
                <p>
                    <span className='font-bold'>₹{product.price}</span>
                </p>
                {quantity > 0 ? (
                    <QuantityStepper
                        quantity={quantity}
                        onDecrease={() => updateCartItemQuantity(product.id, quantity - 1)}
                        onIncrease={() => updateCartItemQuantity(product.id, quantity + 1)}
                        decreaseLabel={`Decrease ${product.name} quantity`}
                        increaseLabel={`Increase ${product.name} quantity`}
                    />
                ) : (
                    <Button
                        onClick={handleAddToCart}
                        className='rounded-full px-5 bg-primary text-primary-foreground hover:bg-primary/90 font-semibold'>
                        <ShoppingBasket />
                        <span>Add</span>
                    </Button>
                )}
            </CardFooter>
        </Card>
    );
};
