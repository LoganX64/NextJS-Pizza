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
                'relative flex h-auto min-h-[136px] flex-col items-center justify-center gap-1.5 rounded-md border-border bg-white px-3 py-3 hover:bg-white',
                isCurrentSelected && 'border-2 border-primary'
            )}>
            <Image
                src={topping.image}
                width={64}
                height={64}
                alt={topping.name}
                className='h-14 w-14 object-contain'
            />
            <h4 className='text-base font-medium'>{topping.name}</h4>
            <p className='text-base'>&#8377;{topping.price}</p>
            {
                isCurrentSelected && <CircleCheckBig className='absolute top-1.5 right-1.5 h-4 w-4 text-primary' />
            }

        </Button>
    )
}
