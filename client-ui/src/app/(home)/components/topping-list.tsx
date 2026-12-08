'use client';
import React from 'react'
import { Topping, ToppingCard } from './topping-card';



export const toppings: Topping[] = [
    { id: '1', name: 'Chicken', image: '/chicken.png', price: 50, isAvailable: true },
    { id: '2', name: 'Jelapeno', image: '/jelapeno.png', price: 50, isAvailable: true },
    { id: '3', name: 'Cheese', image: '/cheese.png', price: 50, isAvailable: true },
];

type PropTypes = {
    selectedToppings: Topping[];
    handleCheckboxCheck: (topping: Topping) => void;
};

export const ToppingsList = ({ selectedToppings, handleCheckboxCheck }: PropTypes) => {
    return (
        <section className='mt-5'>
            <h3 className='text-base font-semibold'>
                Extra Toppings <span className='text-xs font-normal text-muted-foreground'>(optional)</span>
            </h3>
            <div className='mt-2 grid grid-cols-2 gap-2.5 sm:grid-cols-3 sm:gap-3'>
                {
                    toppings.map(topping => {
                        return <ToppingCard
                            topping={topping}
                            key={topping.id}
                            selectedToppings={selectedToppings}
                            handleCheckboxCheck={handleCheckboxCheck}
                        />;
                    })
                }
            </div>

        </section>
    )
}
