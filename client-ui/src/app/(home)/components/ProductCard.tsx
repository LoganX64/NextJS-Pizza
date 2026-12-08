'use client';

import React from 'react';

import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import { cn } from '@/lib/utils';
import type { Product } from '@/data/menu';
import { PizzaCustomizeDialog } from './pizza-customize-dialog';

export type { Product } from '@/data/menu';

type PropTypes = {
    product: Product;
};

export const ProductCard = ({ product }: PropTypes) => {
    const imageHoverClass =
        product.shape === 'square'
            ? 'transition-transform duration-500 group-hover:-translate-y-1 group-hover:scale-105'
            : 'transition-transform duration-500 group-hover:rotate-2 group-hover:scale-105';

    return (
        <Card className='group flex flex-col overflow-hidden rounded-xl border border-stone-200/80 shadow-sm transition-colors duration-200 hover:border-orange-300'>
            {product.isVeg !== undefined && (
                <div className='flex items-center justify-end px-5 pt-4'>
                    <DietaryBadge isVeg={product.isVeg} />
                </div>
            )}
            <CardHeader
                className={cn(
                    'flex items-center justify-center px-5 pb-0',
                    product.isVeg !== undefined ? 'pt-2' : 'pt-5'
                )}>
                <ProductImage
                    src={product.image}
                    alt={product.name}
                    size={150}
                    className={imageHoverClass}
                />
            </CardHeader>
            <CardContent className='px-5 pb-0 pt-4'>
                <h2 className='text-xl font-bold leading-snug'>{product.name}</h2>
                <p className='mt-1.5 min-h-[40px] line-clamp-2 text-sm leading-snug text-muted-foreground'>{product.description}</p>
            </CardContent>
            <CardFooter className='mt-auto flex items-center justify-between px-5 pb-5 pt-4'>
                <p>
                    <span className='text-sm'>From</span>
                    <span className='font-bold'> ₹{product.price}</span>
                </p>
                <PizzaCustomizeDialog product={product}>
                    <button
                        type='button'
                        className='bg-orange-300 hover:bg-orange-500 px-5 py-2 text-sm rounded-full shadow hover:shadow-lg outline-none focus:outline-none ease-linear transition-all duration-150'>
                        Choose
                    </button>
                </PizzaCustomizeDialog>
            </CardFooter>
        </Card>
    );
};
