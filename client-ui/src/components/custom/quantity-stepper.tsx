'use client';

import { Minus, Plus } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

type QuantityStepperProps = {
    quantity: number;
    onDecrease: () => void;
    onIncrease: () => void;
    decreaseLabel?: string;
    increaseLabel?: string;
    className?: string;
};

export const QuantityStepper = ({
    quantity,
    onDecrease,
    onIncrease,
    decreaseLabel = 'Decrease quantity',
    increaseLabel = 'Increase quantity',
    className,
}: QuantityStepperProps) => {
    return (
        <div className={cn('flex items-center justify-center gap-2', className)}>
            <Button variant="outline" size="icon" onClick={onDecrease} aria-label={decreaseLabel}>
                <Minus />
            </Button>
            <span className="w-8 text-center font-bold">{quantity}</span>
            <Button variant="outline" size="icon" onClick={onIncrease} aria-label={increaseLabel}>
                <Plus />
            </Button>
        </div>
    );
};
