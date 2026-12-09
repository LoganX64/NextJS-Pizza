'use client';

import React, { useMemo, useState } from 'react';
import { ShoppingBasket } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogTitle,
    DialogTrigger,
} from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group';
import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import { addToCart } from '@/lib/cart';
import type { Product } from '@/data/menu';
import { Topping } from './topping-card';
import { ToppingsList } from './topping-list';

const SIZES = [
    { value: 'small', label: 'Small', price: 0 },
    { value: 'medium', label: 'Medium', price: 100 },
    { value: 'large', label: 'Large', price: 200 },
] as const;

const CRUSTS = [
    { value: 'thin', label: 'Thin', price: 0 },
    { value: 'thick', label: 'Thick', price: 50 },
] as const;

type Size = typeof SIZES[number]['value'];
type Crust = typeof CRUSTS[number]['value'];

type PizzaCustomizeDialogProps = {
    product: Product;
    children: React.ReactNode;
};

/**
 * Shared pizza customization modal (size, crust, optional toppings).
 * Renders as a bottom sheet with sticky header/footer on mobile and a
 * two-column centered dialog on desktop.
 */
export const PizzaCustomizeDialog = ({ product, children }: PizzaCustomizeDialogProps) => {
    const [open, setOpen] = useState(false);
    const [size, setSize] = useState<Size | ''>('');
    const [crust, setCrust] = useState<Crust | ''>('');
    const [selectedToppings, setSelectedToppings] = useState<Topping[]>([]);
    const [error, setError] = useState('');

    const handleCheckboxCheck = (topping: Topping) => {
        setSelectedToppings((prev) => {
            const isAlreadySelected = prev.some((item) => item.id === topping.id);
            return isAlreadySelected
                ? prev.filter((item) => item.id !== topping.id)
                : [...prev, topping];
        });
    };

    const pricing = useMemo(() => {
        const sizePrice = SIZES.find((option) => option.value === size)?.price ?? 0;
        const crustPrice = CRUSTS.find((option) => option.value === crust)?.price ?? 0;
        const toppingsPrice = selectedToppings.reduce((total, topping) => total + topping.price, 0);

        return {
            sizePrice,
            crustPrice,
            toppingsPrice,
            totalPrice: product.price + sizePrice + crustPrice + toppingsPrice,
        };
    }, [product.price, size, crust, selectedToppings]);

    const handleAddToCart = () => {
        if (!size || !crust) {
            const missingFields = [!size && 'size', !crust && 'crust'].filter(Boolean).join(' and ');
            setError(`Please select a ${missingFields}.`);
            return;
        }

        setError('');

        const toppingIds = [...selectedToppings]
            .map((topping) => topping.id)
            .sort()
            .join('-') || 'none';

        addToCart({
            id: `${product.id}-${size}-${crust}-${toppingIds}`,
            productId: product.id,
            name: product.name,
            image: product.image,
            category: 'pizza',
            size,
            crust,
            toppings: selectedToppings,
            unitPrice: pricing.totalPrice,
        });

        setOpen(false);
    };

    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{children}</DialogTrigger>
            <DialogContent className="inset-x-0 bottom-0 left-0 top-auto flex max-h-[92dvh] w-full max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-b-none rounded-t-2xl border-x-0 border-b-0 bg-background p-0 data-[state=closed]:zoom-out-100 data-[state=open]:zoom-in-100 data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom sm:rounded-b-none sm:rounded-t-2xl md:inset-auto md:left-[50%] md:top-[50%] md:max-h-[90vh] md:w-[calc(100%-2rem)] md:max-w-4xl md:-translate-x-1/2 md:-translate-y-1/2 md:flex-row md:rounded-xl md:border md:data-[state=closed]:zoom-out-95 md:data-[state=open]:zoom-in-95 md:data-[state=closed]:slide-out-to-left-1/2 md:data-[state=closed]:slide-out-to-top-[48%] md:data-[state=open]:slide-in-from-left-1/2 md:data-[state=open]:slide-in-from-top-[48%]">
                <DialogTitle className="sr-only">{product.name}</DialogTitle>
                <DialogDescription className="sr-only">
                    Choose the size, crust and extra toppings for {product.name}.
                </DialogDescription>

                {/* Desktop image column */}
                <div className="hidden bg-white p-6 md:flex md:w-[36%] md:shrink-0 md:items-center md:justify-center">
                    <ProductImage
                        src={product.image}
                        alt={product.name}
                        size={230}
                        className="object-contain"
                    />
                </div>

                {/* Mobile sticky header */}
                <div className="shrink-0 border-b border-stone-200/70 bg-white px-4 pb-3.5 pt-2.5 md:hidden">
                    <div
                        aria-hidden="true"
                        className="mx-auto mb-2.5 h-1 w-10 rounded-full bg-stone-300"
                    />
                    <div className="flex items-center gap-3.5 pr-11">
                        <ProductImage
                            src={product.image}
                            alt={product.name}
                            size={68}
                            className="shrink-0 object-contain"
                        />
                        <div className="min-w-0 flex-1">
                            <div className="mb-1 flex flex-wrap items-center gap-2">
                                <DietaryBadge isVeg={product.isVeg} />
                            </div>
                            <h3 className="truncate text-lg font-bold leading-snug">{product.name}</h3>
                            <p className="mt-0.5 line-clamp-2 text-xs leading-snug text-muted-foreground">
                                {product.description}
                            </p>
                        </div>
                    </div>
                </div>

                {/* Customization body + pinned footer */}
                <div className="flex min-h-0 flex-1 flex-col md:w-[64%]">
                    <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4 scrollbar-hide sm:px-5 md:p-6 md:pb-4">
                        {/* Desktop title block */}
                        <div className="hidden md:block">
                            <div className="mb-1.5 flex items-center gap-2">
                                <DietaryBadge isVeg={product.isVeg} />
                            </div>
                            <h3 className="text-xl font-bold">{product.name}</h3>
                            <p className="mt-1 text-sm text-muted-foreground">{product.description}</p>
                        </div>

                        <div>
                            <h4 className="text-sm font-semibold sm:text-base md:mt-5">
                                Choose the size <span className="text-primary">*</span>
                            </h4>
                            <RadioGroup
                                value={size}
                                onValueChange={(value) => {
                                    setSize(value as Size);
                                    setError('');
                                }}
                                className="mt-2 grid grid-cols-3 gap-2 sm:gap-3">
                                {SIZES.map((option) => (
                                    <div key={option.value}>
                                        <RadioGroupItem
                                            value={option.value}
                                            id={`${product.id}-size-${option.value}`}
                                            className="peer sr-only"
                                            aria-label={option.label}
                                        />
                                        <Label
                                            htmlFor={`${product.id}-size-${option.value}`}
                                            className="flex min-h-[56px] cursor-pointer flex-col items-center justify-center gap-0.5 rounded-lg border border-border bg-white p-2 text-xs font-medium transition-colors hover:bg-accent/50 peer-data-[state=checked]:border-primary peer-data-[state=checked]:bg-orange-50/50 peer-data-[state=checked]:ring-1 peer-data-[state=checked]:ring-primary sm:min-h-[60px] sm:p-2.5 sm:text-sm [&:has([data-state=checked])]:border-primary">
                                            {option.label}
                                            {option.price > 0 && (
                                                <span className="text-[11px] font-normal text-muted-foreground sm:text-xs">
                                                    +₹{option.price}
                                                </span>
                                            )}
                                        </Label>
                                    </div>
                                ))}
                            </RadioGroup>
                        </div>

                        <div>
                            <h4 className="mt-4 text-sm font-semibold sm:mt-5 sm:text-base">
                                Choose the crust <span className="text-primary">*</span>
                            </h4>
                            <RadioGroup
                                value={crust}
                                onValueChange={(value) => {
                                    setCrust(value as Crust);
                                    setError('');
                                }}
                                className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-3 sm:gap-3">
                                {CRUSTS.map((option) => (
                                    <div key={option.value}>
                                        <RadioGroupItem
                                            value={option.value}
                                            id={`${product.id}-crust-${option.value}`}
                                            className="peer sr-only"
                                            aria-label={option.label}
                                        />
                                        <Label
                                            htmlFor={`${product.id}-crust-${option.value}`}
                                            className="flex min-h-[56px] cursor-pointer flex-col items-center justify-center gap-0.5 rounded-lg border border-border bg-white p-2 text-xs font-medium transition-colors hover:bg-accent/50 peer-data-[state=checked]:border-primary peer-data-[state=checked]:bg-orange-50/50 peer-data-[state=checked]:ring-1 peer-data-[state=checked]:ring-primary sm:min-h-[60px] sm:p-2.5 sm:text-sm [&:has([data-state=checked])]:border-primary">
                                            {option.label}
                                            {option.price > 0 && (
                                                <span className="text-[11px] font-normal text-muted-foreground sm:text-xs">
                                                    +₹{option.price}
                                                </span>
                                            )}
                                        </Label>
                                    </div>
                                ))}
                            </RadioGroup>
                        </div>

                        <ToppingsList
                            selectedToppings={selectedToppings}
                            handleCheckboxCheck={handleCheckboxCheck}
                        />

                        <div className="mt-4 rounded-lg bg-muted/70 p-3 text-xs sm:mt-5">
                            <div className="flex justify-between">
                                <span>Base price</span>
                                <span>₹{product.price}</span>
                            </div>
                            {pricing.sizePrice > 0 && (
                                <div className="mt-1 flex justify-between">
                                    <span>Size ({SIZES.find((option) => option.value === size)?.label})</span>
                                    <span>+₹{pricing.sizePrice}</span>
                                </div>
                            )}
                            {pricing.crustPrice > 0 && (
                                <div className="mt-1 flex justify-between">
                                    <span>Crust ({CRUSTS.find((option) => option.value === crust)?.label})</span>
                                    <span>+₹{pricing.crustPrice}</span>
                                </div>
                            )}
                            {pricing.toppingsPrice > 0 && (
                                <div className="mt-1 flex justify-between">
                                    <span>Toppings ({selectedToppings.length})</span>
                                    <span>+₹{pricing.toppingsPrice}</span>
                                </div>
                            )}
                            <div className="mt-2 flex justify-between border-t border-border pt-2 text-sm font-bold">
                                <span>Total</span>
                                <span>₹{pricing.totalPrice}</span>
                            </div>
                        </div>
                    </div>

                    {/* Sticky bottom CTA bar */}
                    <div className="shrink-0 border-t border-stone-200/70 bg-white px-4 py-3.5 sm:px-5 md:border-t-0 md:bg-transparent md:px-6 md:pb-6 md:pt-2">
                        {error && (
                            <p className="mb-2 text-xs font-medium text-destructive">{error}</p>
                        )}
                        <div className="flex items-center justify-between gap-4">
                            <div>
                                <span className="block text-[11px] font-medium uppercase tracking-wide text-muted-foreground md:hidden">
                                    Total
                                </span>
                                <span className="text-lg font-black md:font-bold">
                                    ₹{pricing.totalPrice}
                                </span>
                            </div>
                            <Button
                                onClick={handleAddToCart}
                                className="h-11 rounded-full px-6 text-sm font-bold shadow-sm md:h-9 md:rounded-md md:px-4 md:font-semibold md:shadow-none">
                                <ShoppingBasket />
                                <span className="ml-2">Add to cart</span>
                            </Button>
                        </div>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
};
