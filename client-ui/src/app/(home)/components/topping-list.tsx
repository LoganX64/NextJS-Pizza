'use client';

import React from 'react';

import type { Topping } from '@/lib/api/types';
import { ToppingCard } from './topping-card';

type PropTypes = {
    toppings: Topping[];
    selectedToppings: Topping[];
    handleCheckboxCheck: (topping: Topping) => void;
    maxReached?: boolean;
};

export const ToppingsList = ({
    toppings,
    selectedToppings,
    handleCheckboxCheck,
    maxReached = false,
}: PropTypes) => {
    if (toppings.length === 0) return null;

    return (
        <section className='mt-4 sm:mt-5'>
            <h3 className='text-sm font-semibold sm:text-base'>
                Extra Toppings{' '}
                <span className='text-xs font-normal text-muted-foreground'>
                    (optional, up to 10)
                </span>
            </h3>
            <div className='mt-2 grid grid-cols-3 gap-2 sm:gap-3'>
                {toppings.map((topping) => {
                    const isSelected = selectedToppings.some((item) => item.id === topping.id);
                    return (
                        <ToppingCard
                            topping={topping}
                            key={topping.id}
                            selectedToppings={selectedToppings}
                            handleCheckboxCheck={handleCheckboxCheck}
                            disabled={maxReached && !isSelected}
                        />
                    );
                })}
            </div>
        </section>
    );
};
