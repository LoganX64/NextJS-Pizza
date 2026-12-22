'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import Image from 'next/image';
import { ChevronLeft, ChevronRight } from 'lucide-react';

import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import { PizzaCustomizeDialog } from '@/app/(home)/components/pizza-customize-dialog';
import { endpoints } from '@/lib/api';
import type { Product } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';
import { formatPaise } from '@/lib/format';

type RecommendationsProps = {
    /** Product slugs/IDs already in the cart, excluded by the API. */
    exclude: string[];
};

export function Recommendations({ exclude }: RecommendationsProps) {
    const scrollerRef = useRef<HTMLDivElement>(null);
    const [items, setItems] = useState<Product[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    const excludeKey = useMemo(() => [...new Set(exclude)].filter(Boolean).sort().join(','), [exclude]);

    useEffect(() => {
        let cancelled = false;
        const excluded = excludeKey ? excludeKey.split(',') : [];

        setLoading(true);
        setError('');
        endpoints.catalog
            .listRecommendations({ exclude: excluded, limit: 8 })
            .then((response) => {
                if (cancelled) return;
                setItems(response.data ?? []);
            })
            .catch((err) => {
                if (cancelled) return;
                setItems([]);
                setError(getErrorMessage(err, 'Unable to load recommendations.'));
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });

        return () => {
            cancelled = true;
        };
    }, [excludeKey]);

    const scroll = (direction: 1 | -1) => {
        const scroller = scrollerRef.current;
        if (!scroller) return;

        scroller.scrollBy({ left: direction * scroller.clientWidth * 0.8, behavior: 'smooth' });
    };

    if (loading) {
        return (
            <section className="relative isolate mt-12 sm:mt-16" aria-busy="true">
                <div className="flex items-center gap-3">
                    <Image src="/icons/star.png" alt="" width={34} height={34} className="h-8 w-8 sm:h-9 sm:w-9" />
                    <h2 className="font-display text-2xl font-bold italic leading-tight text-basil sm:text-4xl">
                        You Might Also Like
                    </h2>
                </div>
                <div className="mt-6 flex gap-4 overflow-hidden">
                    {Array.from({ length: 3 }).map((_, index) => (
                        <div
                            key={index}
                            className="h-[320px] w-[260px] shrink-0 animate-pulse rounded-xl border border-border/60 bg-white/70 sm:w-[300px]"
                        />
                    ))}
                </div>
            </section>
        );
    }

    if (error) {
        return (
            <section className="relative isolate mt-12 sm:mt-16">
                <h2 className="font-display text-2xl font-bold italic leading-tight text-basil sm:text-4xl">
                    You Might Also Like
                </h2>
                <p className="mt-4 rounded-2xl border border-border/70 bg-white/70 px-4 py-3 text-sm text-muted-foreground">
                    {error}
                </p>
            </section>
        );
    }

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
                        className="flex snap-x snap-mandatory gap-4 overflow-x-auto scrollbar-hide px-1 pb-3 sm:gap-5">
                        {items.map((product) => (
                            <Card
                                key={product.id}
                                className="group flex w-[260px] shrink-0 snap-start flex-col overflow-hidden rounded-xl border border-border/80 shadow-none transition-colors duration-200 hover:border-primary/50 sm:w-[300px]">
                                <div className="flex items-center justify-end px-5 pt-4">
                                    <DietaryBadge isVeg={product.isVeg ?? undefined} />
                                </div>
                                <CardHeader className="flex items-center justify-center px-5 pb-0 pt-2">
                                    <ProductImage
                                        src={product.imageUrl}
                                        alt={product.name}
                                        size={150}
                                        icon={product.categoryType}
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
                                        <span className="font-bold"> {formatPaise(product.basePricePaise)}</span>
                                    </p>
                                    {product.isAvailable ? (
                                        <PizzaCustomizeDialog product={product}>
                                            <button
                                                type="button"
                                                className="rounded-full bg-primary px-5 py-2 text-sm font-semibold text-primary-foreground outline-none transition-all duration-150 hover:bg-primary/90 focus:outline-none">
                                                Choose
                                            </button>
                                        </PizzaCustomizeDialog>
                                    ) : (
                                        <button
                                            type="button"
                                            disabled
                                            className="cursor-not-allowed rounded-full bg-muted px-5 py-2 text-sm font-semibold text-muted-foreground">
                                            Unavailable
                                        </button>
                                    )}
                                </CardFooter>
                            </Card>
                        ))}
                    </div>

                    <button
                        type="button"
                        onClick={() => scroll(-1)}
                        aria-label="Previous pizzas"
                        className="absolute -left-4 top-1/2 hidden h-10 w-10 -translate-y-1/2 items-center justify-center rounded-full border border-[#e7d5b5] bg-white text-foreground shadow-md transition-colors hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:flex lg:-left-6">
                        <ChevronLeft className="h-5 w-5" aria-hidden="true" />
                    </button>
                    <button
                        type="button"
                        onClick={() => scroll(1)}
                        aria-label="Next pizzas"
                        className="absolute -right-4 top-1/2 hidden h-10 w-10 -translate-y-1/2 items-center justify-center rounded-full border border-[#e7d5b5] bg-white text-foreground shadow-md transition-colors hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring sm:flex lg:-right-6">
                        <ChevronRight className="h-5 w-5" aria-hidden="true" />
                    </button>
                </div>
            </div>
        </section>
    );
}
