'use client';

import { useMemo, useRef } from 'react';
import Image from 'next/image';
import { ChevronLeft, ChevronRight } from 'lucide-react';

import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import { PizzaCustomizeDialog } from '@/app/(home)/components/pizza-customize-dialog';
import { products } from '@/data/menu';

const RECOMMENDED_IDS = [
    'veggie-supreme',
    'bbq-chicken',
    'four-cheese',
    'hawaiian',
    'farmhouse',
    'mexican-fiesta',
];

type RecommendationsProps = {
    cartProductIds: string[];
};

export function Recommendations({ cartProductIds }: RecommendationsProps) {
    const scrollerRef = useRef<HTMLDivElement>(null);

    const items = useMemo(
        () =>
            RECOMMENDED_IDS.map((id) => products.find((product) => product.id === id))
                .filter((product) => product !== undefined)
                .filter((product) => !cartProductIds.includes(product.id)),
        [cartProductIds]
    );

    const scroll = (direction: 1 | -1) => {
        const scroller = scrollerRef.current;
        if (!scroller) return;

        scroller.scrollBy({ left: direction * scroller.clientWidth * 0.8, behavior: 'smooth' });
    };

    if (items.length === 0) return null;

    return (
        <section className="relative isolate mt-12 sm:mt-16">
            <Image
                src="/icons/illustrations/basil.png"
                alt=""
                width={220}
                height={164}
                className="pointer-events-none absolute -right-6 -top-10 z-0 hidden w-28 rotate-[25deg] opacity-90 drop-shadow-[0_10px_16px_rgba(62,36,16,0.25)] lg:block"
            />

            <div className="relative z-10">
                <div className="flex items-center gap-3">
                    <Image src="/icons/star.png" alt="" width={34} height={34} className="h-8 w-8 sm:h-9 sm:w-9" />
                    <h2 className="font-display text-2xl font-bold italic leading-tight text-basil sm:text-4xl">
                        You Might Also Like
                    </h2>
                    <span aria-hidden="true" className="h-px w-12 bg-primary sm:w-20" />
                </div>

                <div className="relative mt-6">
                    <div
                        ref={scrollerRef}
                        className="flex snap-x snap-mandatory gap-4 overflow-x-auto scrollbar-hide px-1 pb-3 sm:gap-5"
                    >
                        {items.map((product) => (
                            <Card
                                key={product.id}
                                className="group flex w-[260px] shrink-0 snap-start flex-col overflow-hidden rounded-xl border border-border/80 shadow-none transition-colors duration-200 hover:border-primary/50 sm:w-[300px]"
                            >
                                <div className="flex items-center justify-end px-5 pt-4">
                                    <DietaryBadge isVeg={product.isVeg} />
                                </div>
                                <CardHeader className="flex items-center justify-center px-5 pb-0 pt-2">
                                    <ProductImage
                                        src={product.image}
                                        alt={product.name}
                                        size={150}
                                        className={
                                            product.shape === 'square'
                                                ? 'scale-110 transition-transform duration-500 group-hover:-translate-y-1 group-hover:scale-[1.15]'
                                                : 'scale-110 transition-transform duration-500 group-hover:rotate-[2.5deg] group-hover:scale-[1.15]'
                                        }
                                    />
                                </CardHeader>
                                <CardContent className="px-5 pb-0 pt-4">
                                    <h3 className="text-xl font-bold leading-snug">{product.name}</h3>
                                    <p className="mt-1.5 line-clamp-2 min-h-[40px] text-sm leading-snug text-muted-foreground">
                                        {product.description}
                                    </p>
                                </CardContent>
                                <CardFooter className="mt-auto flex items-center justify-between px-5 pb-5 pt-0">
                                    <p>
                                        <span className="text-sm">From</span>
                                        <span className="font-bold"> ₹{product.price}</span>
                                    </p>
                                    <PizzaCustomizeDialog product={product}>
                                        <button
                                            type="button"
                                            className="rounded-full bg-primary px-5 py-2 text-sm font-semibold text-primary-foreground outline-none transition-all duration-150 hover:bg-primary/90 focus:outline-none"
                                        >
                                            Choose
                                        </button>
                                    </PizzaCustomizeDialog>
                                </CardFooter>
                            </Card>
                        ))}
                    </div>

                    <button
                        type="button"
                        onClick={() => scroll(-1)}
                        aria-label="Previous pizzas"
                        className="absolute -left-4 top-1/2 hidden h-10 w-10 -translate-y-1/2 items-center justify-center rounded-full border border-[#e7d5b5] bg-white text-foreground shadow-md transition-colors hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:flex lg:-left-6"
                    >
                        <ChevronLeft className="h-5 w-5" aria-hidden="true" />
                    </button>
                    <button
                        type="button"
                        onClick={() => scroll(1)}
                        aria-label="Next pizzas"
                        className="absolute -right-4 top-1/2 hidden h-10 w-10 -translate-y-1/2 items-center justify-center rounded-full border border-[#e7d5b5] bg-white text-foreground shadow-md transition-colors hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:flex lg:-right-6"
                    >
                        <ChevronRight className="h-5 w-5" aria-hidden="true" />
                    </button>
                </div>
            </div>
        </section>
    );
}
