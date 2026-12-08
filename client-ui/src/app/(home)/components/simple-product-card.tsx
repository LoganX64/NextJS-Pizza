'use client';

import { useEffect, useRef, useState } from 'react';

import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { ProductImage } from '@/components/custom/product-image';
import { addToCart, type CartCategory } from '@/lib/cart';
import { cn } from '@/lib/utils';
import type { Product } from './ProductCard';

type SimpleProductCardProps = {
    product: Product;
    category: Exclude<CartCategory, 'pizza'>;
};

export const SimpleProductCard = ({ product, category }: SimpleProductCardProps) => {
    const [isAdded, setIsAdded] = useState(false);
    const resetTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

    useEffect(() => {
        return () => {
            if (resetTimer.current) clearTimeout(resetTimer.current);
        };
    }, []);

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

        setIsAdded(true);
        if (resetTimer.current) clearTimeout(resetTimer.current);
        resetTimer.current = setTimeout(() => setIsAdded(false), 1500);
    };

    return (
        <Card className='flex flex-col overflow-hidden border-none rounded-xl'>
            <CardHeader className='flex items-center justify-center px-5 pb-0 pt-5'>
                <ProductImage
                    src={product.image}
                    alt={product.name}
                    size={150}
                    icon={category}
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
                    <span className='text-sm'>From</span>
                    <span className='font-bold'> ₹{product.price}</span>
                </p>
                <button
                    onClick={handleAddToCart}
                    className={cn(
                        'px-5 py-2 text-sm rounded-full shadow hover:shadow-lg outline-none focus:outline-none ease-linear transition-all duration-150',
                        isAdded
                            ? 'bg-green-500 hover:bg-green-500'
                            : 'bg-orange-300 hover:bg-orange-500'
                    )}>
                    <span>{isAdded ? 'Added' : 'Add'}</span>
                </button>
            </CardFooter>
        </Card>
    );
};
