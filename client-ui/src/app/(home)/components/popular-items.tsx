'use client';

import { useEffect, useState } from 'react';
import { ArrowRight } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { DietaryBadge } from '@/components/custom/dietary-badge';
import { ProductImage } from '@/components/custom/product-image';
import { endpoints } from '@/lib/api';
import type { PopularItem as ApiPopularItem } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';
import { formatPaise } from '@/lib/format';
import { cn } from '@/lib/utils';
import { PizzaCustomizeDialog } from './pizza-customize-dialog';

export type PopularItem = ApiPopularItem;

type RankedPopularItem = PopularItem;

type DietaryFilter = 'all' | 'veg' | 'non-veg';

const FILTER_OPTIONS: { value: DietaryFilter; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'veg', label: 'Veg' },
    { value: 'non-veg', label: 'Non-Veg' },
];

const CHOOSE_BUTTON_CLASS =
    'bg-primary text-primary-foreground hover:bg-primary/90 px-5 py-2 text-sm font-semibold rounded-full shadow-sm hover:shadow outline-none focus:outline-none transition-all duration-150';

const ChooseAction = ({ product }: { product: PopularItem['product'] }) => {
    if (!product.isAvailable) {
        return (
            <button
                type="button"
                disabled
                className="cursor-not-allowed rounded-full bg-muted px-5 py-2 text-sm font-semibold text-muted-foreground">
                Unavailable
            </button>
        );
    }

    return (
        <PizzaCustomizeDialog product={product}>
            <button type="button" className={CHOOSE_BUTTON_CLASS}>
                Choose
            </button>
        </PizzaCustomizeDialog>
    );
};

const SpotlightPopularCard = ({ product, tag, rank }: RankedPopularItem) => {
    return (
        <Card className="group flex flex-col overflow-hidden rounded-xl border border-transparent shadow-sm transition-colors duration-200 hover:border-primary/50 sm:flex-row sm:items-center">
            <div className="flex shrink-0 items-center justify-center px-5 pb-0 pt-5 sm:pb-5 sm:pl-6 sm:pr-2">
                <ProductImage
                    src={product.imageUrl}
                    alt={product.name}
                    size={160}
                    className="transition-transform duration-500 group-hover:rotate-3 group-hover:scale-105"
                />
            </div>

            <div className="flex flex-1 flex-col">
                <CardContent className="px-5 pb-0 pt-4 sm:pt-5">
                    <div className="mb-2.5 flex flex-wrap items-center gap-2">
                        <span className="inline-flex items-center rounded-full bg-primary px-2.5 py-0.5 text-[11px] font-bold uppercase tracking-wide text-primary-foreground">
                            #{rank} · {tag}
                        </span>
                        <DietaryBadge isVeg={product.isVeg ?? undefined} />
                    </div>
                    <h3 className="text-xl font-bold leading-snug">{product.name}</h3>
                    <p className="mt-1.5 line-clamp-2 text-sm leading-snug text-muted-foreground">
                        {product.description}
                    </p>
                    {!product.isAvailable && (
                        <p className="mt-2 text-xs font-semibold text-destructive">
                            Currently unavailable
                        </p>
                    )}
                </CardContent>

                <CardFooter className="mt-auto flex items-center justify-between px-5 pb-5 pt-4">
                    <p>
                        <span className="text-sm">From</span>
                        <span className="font-bold"> {formatPaise(product.basePricePaise)}</span>
                    </p>
                    <ChooseAction product={product} />
                </CardFooter>
            </div>
        </Card>
    );
};

const CompactPopularCard = ({ product, tag, rank }: RankedPopularItem) => {
    return (
        <Card className="group flex flex-col overflow-hidden rounded-xl border border-transparent shadow-sm transition-colors duration-200 hover:border-primary/50">
            <div className="flex flex-wrap items-center justify-between gap-2 px-5 pt-5">
                <span className="inline-flex items-center rounded-full bg-primary px-2.5 py-0.5 text-[11px] font-bold uppercase tracking-wide text-primary-foreground">
                    #{rank} · {tag}
                </span>
                <DietaryBadge isVeg={product.isVeg ?? undefined} />
            </div>

            <CardHeader className="flex items-center justify-center px-5 pb-0 pt-4">
                <ProductImage
                    src={product.imageUrl}
                    alt={product.name}
                    size={150}
                    className="transition-transform duration-500 group-hover:rotate-2 group-hover:scale-105"
                />
            </CardHeader>

            <CardContent className="px-5 pb-0 pt-4">
                <h3 className="text-xl font-bold leading-snug">{product.name}</h3>
                <p className="mt-1.5 min-h-[40px] line-clamp-2 text-sm leading-snug text-muted-foreground">
                    {product.description}
                </p>
                {!product.isAvailable && (
                    <p className="mt-2 text-xs font-semibold text-destructive">Currently unavailable</p>
                )}
            </CardContent>

            <CardFooter className="mt-auto flex items-center justify-between px-5 pb-5 pt-4">
                <p>
                    <span className="text-sm">From</span>
                    <span className="font-bold"> {formatPaise(product.basePricePaise)}</span>
                </p>
                <ChooseAction product={product} />
            </CardFooter>
        </Card>
    );
};

const PopularItemsGrid = ({
    items,
    filter,
}: {
    items: RankedPopularItem[];
    filter: DietaryFilter;
}) => {
    if (items.length === 0) {
        return (
            <div className="rounded-xl border border-dashed border-primary/30 bg-white/70 p-10 text-center text-sm text-muted-foreground">
                No popular pizzas match this filter right now.
            </div>
        );
    }

    const useAllHorizontal = filter !== 'all' || items.length <= 4;
    const spotlightItems = useAllHorizontal ? items : items.slice(0, 2);
    const remainingItems = useAllHorizontal ? [] : items.slice(2);

    const remainingGridClass =
        remainingItems.length === 3
            ? 'sm:grid-cols-2 lg:grid-cols-3'
            : 'sm:grid-cols-2 xl:grid-cols-4';

    return (
        <div className="space-y-6">
            <div
                className={cn(
                    'grid grid-cols-1 gap-6',
                    spotlightItems.length > 1 && 'lg:grid-cols-2'
                )}>
                {spotlightItems.map((item) => (
                    <SpotlightPopularCard
                        key={item.product.id}
                        product={item.product}
                        tag={item.tag}
                        rank={item.rank}
                    />
                ))}
            </div>

            {remainingItems.length > 0 && (
                <div className={cn('grid grid-cols-1 gap-6', remainingGridClass)}>
                    {remainingItems.map((item) => (
                        <CompactPopularCard
                            key={item.product.id}
                            product={item.product}
                            tag={item.tag}
                            rank={item.rank}
                        />
                    ))}
                </div>
            )}
        </div>
    );
};

export const PopularItems = () => {
    const [filter, setFilter] = useState<DietaryFilter>('all');
    const [items, setItems] = useState<RankedPopularItem[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const [reloadKey, setReloadKey] = useState(0);

    useEffect(() => {
        let cancelled = false;
        setLoading(true);
        setError(null);

        endpoints.catalog
            .listPopular(filter)
            .then((response) => {
                if (cancelled) return;
                const ranked = (response.data ?? [])
                    .map((item, index) => ({
                        ...item,
                        rank: item.rank || index + 1,
                    }))
                    .sort((a, b) => a.rank - b.rank);
                setItems(ranked);
            })
            .catch((err) => {
                if (cancelled) return;
                setItems([]);
                setError(getErrorMessage(err, 'Unable to load popular items. Please try again.'));
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });

        return () => {
            cancelled = true;
        };
    }, [filter, reloadKey]);

    return (
        <section
            id="popular"
            aria-labelledby="popular-heading"
            className="border-y border-border bg-cream/75">
            <div className="container py-12 sm:py-16">
                <Tabs value={filter} onValueChange={(value) => setFilter(value as DietaryFilter)}>
                    <div className="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
                        <div className="max-w-xl">
                            <h2
                                id="popular-heading"
                                className="text-3xl font-black tracking-tight text-foreground sm:text-4xl">
                                Popular Items
                            </h2>
                            <p className="mt-2 text-sm text-muted-foreground sm:text-base">
                                Our most ordered pizzas, baked fresh to order.
                            </p>
                        </div>

                        <div className="flex flex-wrap items-center justify-between gap-3 sm:justify-start">
                            <TabsList className="w-fit max-w-full overflow-x-auto scrollbar-hide">
                                {FILTER_OPTIONS.map((option) => (
                                    <TabsTrigger
                                        key={option.value}
                                        value={option.value}
                                        className="text-sm sm:text-base">
                                        {option.label}
                                    </TabsTrigger>
                                ))}
                            </TabsList>

                            <a
                                href="#menu"
                                className="inline-flex items-center gap-1.5 rounded-full px-3 py-2 text-sm font-bold text-foreground transition-colors hover:text-primary">
                                <span>Full menu</span>
                                <ArrowRight className="h-4 w-4" />
                            </a>
                        </div>
                    </div>

                    {FILTER_OPTIONS.map((option) => (
                        <TabsContent key={option.value} value={option.value} className="mt-8">
                            {loading ? (
                                <div
                                    aria-busy="true"
                                    aria-label="Loading popular items"
                                    className="grid grid-cols-1 gap-6 sm:grid-cols-2">
                                    {Array.from({ length: 4 }).map((_, index) => (
                                        <div
                                            key={index}
                                            className="flex h-[260px] animate-pulse flex-col items-center justify-center gap-4 rounded-xl border border-border/60 bg-white/70 p-5">
                                            <div className="h-[140px] w-[140px] rounded-full bg-muted" />
                                            <div className="h-5 w-2/3 rounded bg-muted" />
                                            <div className="h-4 w-1/2 rounded bg-muted" />
                                        </div>
                                    ))}
                                </div>
                            ) : error ? (
                                <div
                                    role="alert"
                                    className="rounded-2xl border border-destructive/30 bg-white/80 p-10 text-center text-sm text-destructive">
                                    <p>{error}</p>
                                    <Button
                                        type="button"
                                        variant="outline"
                                        className="mt-4"
                                        onClick={() => setReloadKey((key) => key + 1)}>
                                        Try again
                                    </Button>
                                </div>
                            ) : (
                                <PopularItemsGrid items={items} filter={option.value} />
                            )}
                        </TabsContent>
                    ))}
                </Tabs>
            </div>
        </section>
    );
};
