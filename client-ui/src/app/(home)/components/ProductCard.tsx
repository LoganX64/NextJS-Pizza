'use client';

import React from 'react';

import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { ProductImage } from '@/components/custom/product-image';
import type { Product } from '@/data/menu';
import { PizzaCustomizeDialog } from './pizza-customize-dialog';

export type { Product } from '@/data/menu';

type PropTypes = {
    product: Product;
};

export const ProductCard = ({ product }: PropTypes) => {
    return (
        <Card className='flex flex-col overflow-hidden border-none rounded-xl'>
            <CardHeader className='flex items-center justify-center px-5 pb-0 pt-5'>
                <ProductImage src={product.image} alt={product.name} size={150} />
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
