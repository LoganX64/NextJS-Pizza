'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import { ChevronLeft, ChevronRight } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';
import { ProductCard, type Product } from './ProductCard';

export type PopularItem = {
    product: Product;
    tag: string;
};

type PopularItemsProps = {
    items: PopularItem[];
};

export const PopularItems = ({ items }: PopularItemsProps) => {
    const scrollerRef = useRef<HTMLDivElement>(null);
    const [canScrollLeft, setCanScrollLeft] = useState(false);
    const [canScrollRight, setCanScrollRight] = useState(false);

    const updateScrollState = useCallback(() => {
        const scroller = scrollerRef.current;
        if (!scroller) return;

        const maxScrollLeft = scroller.scrollWidth - scroller.clientWidth;
        setCanScrollLeft(scroller.scrollLeft > 4);
        setCanScrollRight(scroller.scrollLeft < maxScrollLeft - 4);
    }, []);

    useEffect(() => {
        const scroller = scrollerRef.current;
        if (!scroller) return;

        updateScrollState();
        const observer = new ResizeObserver(updateScrollState);
        observer.observe(scroller);

        return () => observer.disconnect();
    }, [updateScrollState]);

    const scrollByCard = (direction: 1 | -1) => {
        const scroller = scrollerRef.current;
        if (!scroller) return;

        const card = scroller.querySelector<HTMLElement>('[data-popular-card]');
        const amount = card ? card.offsetWidth + 24 : scroller.clientWidth * 0.8;
        scroller.scrollBy({ left: amount * direction, behavior: 'smooth' });
    };

    return (
        <section id="popular" className="bg-gradient-to-b from-orange-50 via-amber-50 to-white">
            <div className="container py-14">
                <div className="max-w-xl">
                    <h2 className="text-3xl font-black sm:text-4xl">Popular Items</h2>
                    <p className="mt-2 text-sm text-muted-foreground sm:text-base">
                        The pizzas our customers keep coming back for — handpicked and baked fresh every time.
                    </p>
                </div>

                <div className="relative mt-8">
                    <div
                        ref={scrollerRef}
                        onScroll={updateScrollState}
                        className="-mx-4 flex snap-x snap-mandatory gap-6 overflow-x-auto px-4 pb-2 scrollbar-hide sm:mx-0 sm:px-0">
                        {items.map(({ product, tag }) => (
                            <div
                                key={product.id}
                                data-popular-card
                                className="relative w-[260px] shrink-0 snap-start sm:w-[280px]">
                                <span className="absolute left-4 top-4 z-10 rounded-full bg-primary px-3 py-1 text-[11px] font-bold uppercase tracking-wide text-primary-foreground shadow-md">
                                    {tag}
                                </span>
                                <ProductCard product={product} />
                            </div>
                        ))}
                    </div>

                    <Button
                        type="button"
                        variant="outline"
                        size="icon"
                        onClick={() => scrollByCard(-1)}
                        disabled={!canScrollLeft}
                        aria-label="Scroll popular items left"
                        className={cn(
                            'absolute left-0 top-1/2 z-20 hidden h-12 w-12 -translate-x-1/2 -translate-y-1/2 rounded-full border-0 bg-white/95 text-foreground shadow-xl backdrop-blur transition-all duration-300 hover:scale-105 hover:bg-primary hover:text-primary-foreground sm:inline-flex',
                            !canScrollLeft && 'pointer-events-none opacity-0'
                        )}>
                        <ChevronLeft className="h-5 w-5" strokeWidth={2.5} />
                    </Button>
                    <Button
                        type="button"
                        variant="outline"
                        size="icon"
                        onClick={() => scrollByCard(1)}
                        disabled={!canScrollRight}
                        aria-label="Scroll popular items right"
                        className={cn(
                            'absolute right-0 top-1/2 z-20 hidden h-12 w-12 -translate-y-1/2 translate-x-1/2 rounded-full border-0 bg-white/95 text-foreground shadow-xl backdrop-blur transition-all duration-300 hover:scale-105 hover:bg-primary hover:text-primary-foreground sm:inline-flex',
                            !canScrollRight && 'pointer-events-none opacity-0'
                        )}>
                        <ChevronRight className="h-5 w-5" strokeWidth={2.5} />
                    </Button>
                </div>
            </div>
        </section>
    );
};
