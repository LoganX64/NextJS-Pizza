'use client';

import React from 'react';
import Image from 'next/image';
import { CircleCheckBig } from 'lucide-react';

import { Button } from '@/components/ui/button';
import type { Topping } from '@/lib/api/types';
import { formatPaise } from '@/lib/format';
import { cn } from '@/lib/utils';

export type { Topping } from '@/lib/api/types';

type PropTypes = {
    topping: Topping;
    selectedToppings: Topping[];
    handleCheckboxCheck: (topping: Topping) => void;
    disabled?: boolean;
};

export const ToppingCard = ({
    topping,
    selectedToppings,
    handleCheckboxCheck,
    disabled = false,
}: PropTypes) => {
    const isCurrentSelected = selectedToppings.some((element) => element.id === topping.id);
    const isUnavailable = !topping.isAvailable;
    const isDisabled = disabled || isUnavailable;

    return (
        <Button
            type='button'
            disabled={isDisabled}
            onClick={() => handleCheckboxCheck(topping)}
            variant={'outline'}
            aria-pressed={isCurrentSelected}
            className={cn(
                'relative flex h-auto min-h-[88px] flex-col items-center justify-center gap-1 rounded-lg border-border bg-white px-2 py-2 hover:bg-white sm:min-h-[100px] sm:px-3 sm:py-2.5',
                isCurrentSelected && 'border-2 border-primary bg-red-50/40',
                isDisabled && 'cursor-not-allowed opacity-55'
            )}>
            {topping.imageUrl ? (
                <Image
                    src={topping.imageUrl}
                    width={56}
                    height={56}
                    alt={topping.name}
                    unoptimized={/^https?:\/\//i.test(topping.imageUrl)}
                    className='h-9 w-9 object-contain sm:h-11 sm:w-11'
                />
            ) : (
                <span className='flex h-9 w-9 items-center justify-center rounded-full bg-cream text-xs font-bold text-primary/60 sm:h-11 sm:w-11'>
                    {topping.name.slice(0, 1)}
                </span>
            )}
            <h4 className='text-xs font-medium sm:text-sm'>{topping.name}</h4>
            <p className='text-xs sm:text-sm'>
                {isUnavailable ? 'Unavailable' : formatPaise(topping.pricePaise)}
            </p>
            {isCurrentSelected && (
                <CircleCheckBig className='absolute right-1 top-1 h-4 w-4 text-primary' />
            )}
        </Button>
    );
};
