'use client';
import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from '@/components/ui/dialog';
import { Label } from '@/components/ui/label';
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group';
import { Button } from '@/components/ui/button';
import { ShoppingBasket } from 'lucide-react';

import React, { useMemo, useState } from 'react'
import { ToppingsList } from './topping-list';
import { Topping } from './topping-card';
import { addToCart } from '@/lib/cart';
import { ProductImage } from '@/components/custom/product-image';

export type Product = {
    id: string;
    name: string;
    description: string;
    image: string;
    price: number;
    isVeg?: boolean;
};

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

type PropTypes = {
    product: Product
};

export const ProductCard = ({ product }: PropTypes) => {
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
        <Card className='flex flex-col overflow-hidden border-none rounded-xl'>
            <CardHeader className='flex items-center justify-center px-5 pb-0 pt-5'>
                <ProductImage src={product.image} alt={product.name} size={150} />
                {/* <CardDescription>Card Description</CardDescription> */}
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
                <Dialog open={open} onOpenChange={setOpen}>
                    <DialogTrigger className='bg-orange-300 hover:bg-orange-500 px-5 py-2 text-sm rounded-full shadow hover:shadow-lg outline-none focus:outline-none ease-linear transition-all duration-150'>
                        Choose</DialogTrigger>
                    <DialogContent className='w-[calc(100%-2rem)] max-w-4xl p-0 max-h-[90vh] overflow-y-auto scrollbar-hide'>
                        <DialogTitle className='sr-only'>{product.name}</DialogTitle>
                        <DialogDescription className='sr-only'>
                            Choose the size, crust and extra toppings for {product.name}.
                        </DialogDescription>
                        <div className='flex flex-col md:flex-row'>
                            <div className='flex w-full items-center justify-center rounded-t-lg bg-white p-5 md:w-[36%] md:rounded-l-lg md:rounded-tr-none'>
                                <ProductImage
                                    src={product.image}
                                    alt={product.name}
                                    size={240}
                                    className='h-auto max-w-full object-contain'
                                />
                            </div>
                            <div className='w-full p-5 md:w-[64%]'>
                                <h3 className='text-xl font-bold'>{product.name}</h3>
                                <p className='mt-1 text-sm text-muted-foreground'>{product.description}</p>
                                <div>
                                    <h4 className="mt-5 text-base font-semibold">
                                        Choose the size <span className='text-primary'>*</span>
                                    </h4>
                                    <RadioGroup
                                        value={size}
                                        onValueChange={(value) => {
                                            setSize(value as Size);
                                            setError('');
                                        }}
                                        className="grid grid-cols-3 gap-3 mt-2">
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
                                                    className="flex min-h-[60px] cursor-pointer flex-col items-center justify-center gap-0.5 rounded-md border border-border bg-white p-2.5 text-sm font-medium transition-colors hover:bg-accent/50 peer-data-[state=checked]:border-primary peer-data-[state=checked]:ring-1 peer-data-[state=checked]:ring-primary [&:has([data-state=checked])]:border-primary">
                                                    {option.label}
                                                    {option.price > 0 && (
                                                        <span className='text-xs font-normal text-muted-foreground'>+₹{option.price}</span>
                                                    )}
                                                </Label>
                                            </div>
                                        ))}
                                    </RadioGroup>
                                </div>
                                <div>
                                    <h4 className="mt-5 text-base font-semibold">
                                        Choose the crust <span className='text-primary'>*</span>
                                    </h4>
                                    <RadioGroup
                                        value={crust}
                                        onValueChange={(value) => {
                                            setCrust(value as Crust);
                                            setError('');
                                        }}
                                        className="grid grid-cols-3 gap-3 mt-2">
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
                                                    className="flex min-h-[60px] cursor-pointer flex-col items-center justify-center gap-0.5 rounded-md border border-border bg-white p-2.5 text-sm font-medium transition-colors hover:bg-accent/50 peer-data-[state=checked]:border-primary peer-data-[state=checked]:ring-1 peer-data-[state=checked]:ring-primary [&:has([data-state=checked])]:border-primary">
                                                    {option.label}
                                                    {option.price > 0 && (
                                                        <span className='text-xs font-normal text-muted-foreground'>+₹{option.price}</span>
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

                                <div className="mt-5 rounded-md bg-muted/70 p-3 text-xs">
                                    <div className="flex justify-between">
                                        <span>Base price</span>
                                        <span>₹{product.price}</span>
                                    </div>
                                    {pricing.sizePrice > 0 && (
                                        <div className="flex justify-between">
                                            <span>Size ({SIZES.find((option) => option.value === size)?.label})</span>
                                            <span>+₹{pricing.sizePrice}</span>
                                        </div>
                                    )}
                                    {pricing.crustPrice > 0 && (
                                        <div className="flex justify-between">
                                            <span>Crust ({CRUSTS.find((option) => option.value === crust)?.label})</span>
                                            <span>+₹{pricing.crustPrice}</span>
                                        </div>
                                    )}
                                    {pricing.toppingsPrice > 0 && (
                                        <div className="flex justify-between">
                                            <span>Toppings ({selectedToppings.length})</span>
                                            <span>+₹{pricing.toppingsPrice}</span>
                                        </div>
                                    )}
                                    <div className="mt-2 flex justify-between border-t border-border pt-2 text-sm font-bold">
                                        <span>Total</span>
                                        <span>₹{pricing.totalPrice}</span>
                                    </div>
                                </div>

                                {error && <p className='text-xs text-destructive mt-2'>{error}</p>}

                                <div className="mt-5 flex items-center justify-between">
                                    <span className="text-lg font-bold">₹{pricing.totalPrice}</span>
                                    <Button
                                        onClick={handleAddToCart}
                                        className='h-9 rounded-md px-4 text-sm font-semibold'>
                                        <ShoppingBasket />
                                        <span className="ml-2">Add to cart</span>
                                    </Button>
                                </div>
                            </div>
                        </div>
                    </DialogContent>
                </Dialog>


            </CardFooter>
        </Card>

    )
};
