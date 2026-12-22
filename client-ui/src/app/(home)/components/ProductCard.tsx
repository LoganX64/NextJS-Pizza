'use client';

import React from 'react';

import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import type { Product } from '@/lib/api/types';
import { formatPaise } from '@/lib/format';
import { cn } from '@/lib/utils';
import { PizzaCustomizeDialog } from './pizza-customize-dialog';

export type { Product } from '@/lib/api/types';

type PropTypes = {
    product: Product;
};

export const ProductCard = ({ product }: PropTypes) => {
    const imageHoverClass =
        product.shape === 'square'
            ? 'scale-110 transition-transform duration-500 group-hover:-translate-y-1 group-hover:scale-[1.15]'
            : 'scale-110 transition-transform duration-500 group-hover:rotate-[2.5deg] group-hover:scale-[1.15]';

    return (
        <Card className='group flex flex-col overflow-hidden rounded-xl border border-border/80 shadow-sm transition-colors duration-200 hover:border-primary/50'>
            {product.isVeg != null && (
                <div className='flex items-center justify-end px-5 pt-4'>
                    <DietaryBadge isVeg={product.isVeg ?? undefined} />
                </div>
            )}
            <CardHeader
                className={cn(
                    'flex items-center justify-center px-5 pb-0',
                    product.isVeg != null ? 'pt-2' : 'pt-5'
                )}>
                <ProductImage
                    src={product.imageUrl}
                    alt={product.name}
                    size={150}
                    className={imageHoverClass}
                />
            </CardHeader>
            <CardContent className='px-5 pb-0 pt-4'>
                <h2 className='text-xl font-bold leading-snug'>{product.name}</h2>
                <p className='mt-1.5 min-h-[40px] line-clamp-2 text-sm leading-snug text-muted-foreground'>{product.description}</p>
                {!product.isAvailable && (
                    <p className='mt-2 text-xs font-semibold text-destructive'>Currently unavailable</p>
                )}
            </CardContent>
            <CardFooter className='mt-auto flex items-center justify-between px-5 pb-5 pt-0'>
                <p>
                    <span className='text-sm'>From</span>
                    <span className='font-bold'> {formatPaise(product.basePricePaise)}</span>
                </p>
                {product.isAvailable ? (
                    <PizzaCustomizeDialog product={product}>
                        <button
                            type='button'
                            className='bg-primary text-primary-foreground hover:bg-primary/90 px-5 py-2 text-sm font-semibold rounded-full shadow-sm hover:shadow outline-none focus:outline-none transition-all duration-150'>
                            Choose
                        </button>
                    </PizzaCustomizeDialog>
                ) : (
                    <button
                        type='button'
                        disabled
                        className='cursor-not-allowed rounded-full bg-muted px-5 py-2 text-sm font-semibold text-muted-foreground'>
                        Unavailable
                    </button>
                )}
            </CardFooter>
        </Card>
    );
};
