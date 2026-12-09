'use client';
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils';
import { CircleCheckBig } from 'lucide-react';
import Image from 'next/image'
import React from 'react'
export type Topping = {
    id: string;
    name: string;
    price: number;
    image: string;
    isAvailable: boolean;
}
type propType = {
    topping: Topping;
    selectedToppings: Topping[];
    handleCheckboxCheck: (topping: Topping) => void;
}

export const ToppingCard = ({ topping, selectedToppings, handleCheckboxCheck }: propType) => {

    const isCurrentSelected = selectedToppings.some((element) => element.id === topping.id);

    return (
        <Button
            type="button"
            onClick={() => handleCheckboxCheck(topping)}
            variant={'outline'}
            className={cn(
                'relative flex h-auto min-h-[88px] flex-col items-center justify-center gap-1 rounded-lg border-border bg-white px-2 py-2 hover:bg-white sm:min-h-[100px] sm:px-3 sm:py-2.5',
                isCurrentSelected && 'border-2 border-primary bg-orange-50/40'
            )}>
            <Image
                src={topping.image}
                width={56}
                height={56}
                alt={topping.name}
                className='h-9 w-9 object-contain sm:h-11 sm:w-11'
            />
            <h4 className='text-xs font-medium sm:text-sm'>{topping.name}</h4>
            <p className='text-xs sm:text-sm'>&#8377;{topping.price}</p>
            {
                isCurrentSelected && <CircleCheckBig className='absolute top-1 right-1 h-4 w-4 text-primary' />
            }

        </Button>
    )
}
