'use client';

import { useMemo } from 'react';
import { ArrowRight, Flame } from 'lucide-react';

import { Card, CardContent, CardFooter, CardHeader } from '@/components/ui/card';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { ProductImage } from '@/components/custom/product-image';
import { cn } from '@/lib/utils';
import type { Product } from '@/data/menu';
import { PizzaCustomizeDialog } from './pizza-customize-dialog';

export type PopularItem = {
    product: Product;
    tag: string;
};

type PopularItemsProps = {
    items: PopularItem[];
};

type RankedPopularItem = PopularItem & { rank: number };
type DietaryFilter = 'all' | 'veg' | 'non-veg';

const FILTER_OPTIONS: { value: DietaryFilter; label: string }[] = [
    { value: 'all', label: 'All' },
    { value: 'veg', label: 'Veg' },
    { value: 'non-veg', label: 'Non-Veg' },
];

const CHOOSE_BUTTON_CLASS =
    'bg-orange-300 hover:bg-orange-500 px-5 py-2 text-sm rounded-full shadow hover:shadow-lg outline-none focus:outline-none ease-linear transition-all duration-150';

const DietaryBadge = ({ isVeg }: { isVeg?: boolean }) => {
    if (isVeg === undefined) return null;

    return (
        <span
            className={cn(
                'inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-semibold',
                isVeg ? 'bg-emerald-50 text-emerald-700' : 'bg-rose-50 text-rose-700'
            )}>
            <span
                aria-hidden="true"
                className={cn(
                    'flex h-3 w-3 items-center justify-center rounded-[3px] border',
                    isVeg ? 'border-emerald-600' : 'border-rose-600'
                )}>
                <span
                    className={cn(
                        'h-1.5 w-1.5 rounded-full',
                        isVeg ? 'bg-emerald-600' : 'bg-rose-600'
                    )}
                />
            </span>
            {isVeg ? 'Veg' : 'Non-Veg'}
        </span>
    );
};

const SpotlightPopularCard = ({ product, tag, rank }: RankedPopularItem) => {
    return (
        <Card className="group flex flex-col overflow-hidden rounded-xl border border-transparent shadow-sm transition-colors duration-200 hover:border-orange-300 sm:flex-row sm:items-center">
            <div className="flex shrink-0 items-center justify-center px-5 pb-0 pt-5 sm:pb-5 sm:pl-6 sm:pr-2">
                <ProductImage
                    src={product.image}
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
                        <DietaryBadge isVeg={product.isVeg} />
                    </div>
                    <h3 className="text-xl font-bold leading-snug">{product.name}</h3>
                    <p className="mt-1.5 line-clamp-2 text-sm leading-snug text-muted-foreground">
                        {product.description}
                    </p>
                </CardContent>

                <CardFooter className="mt-auto flex items-center justify-between px-5 pb-5 pt-4">
                    <p>
                        <span className="text-sm">From</span>
                        <span className="font-bold"> ₹{product.price}</span>
                    </p>
                    <PizzaCustomizeDialog product={product}>
                        <button type="button" className={CHOOSE_BUTTON_CLASS}>
                            Choose
                        </button>
                    </PizzaCustomizeDialog>
                </CardFooter>
            </div>
        </Card>
    );
};

const CompactPopularCard = ({ product, tag, rank }: RankedPopularItem) => {
    return (
        <Card className="group flex flex-col overflow-hidden rounded-xl border border-transparent shadow-sm transition-colors duration-200 hover:border-orange-300">
            <div className="flex items-center justify-between gap-2 px-5 pt-5">
                <span className="inline-flex items-center rounded-full bg-primary px-2.5 py-0.5 text-[11px] font-bold uppercase tracking-wide text-primary-foreground">
                    #{rank} · {tag}
                </span>
                <DietaryBadge isVeg={product.isVeg} />
            </div>

            <CardHeader className="flex items-center justify-center px-5 pb-0 pt-4">
                <ProductImage
                    src={product.image}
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
            </CardContent>

            <CardFooter className="mt-auto flex items-center justify-between px-5 pb-5 pt-4">
                <p>
                    <span className="text-sm">From</span>
                    <span className="font-bold"> ₹{product.price}</span>
                </p>
                <PizzaCustomizeDialog product={product}>
                    <button type="button" className={CHOOSE_BUTTON_CLASS}>
                        Choose
                    </button>
                </PizzaCustomizeDialog>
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
            <div className="rounded-xl border border-dashed border-orange-200 bg-white/70 p-10 text-center text-sm text-muted-foreground">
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
            : 'sm:grid-cols-2 lg:grid-cols-4';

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

export const PopularItems = ({ items }: PopularItemsProps) => {
    const rankedItems = useMemo<RankedPopularItem[]>(
        () => items.map((item, index) => ({ ...item, rank: index + 1 })),
        [items]
    );

    const itemsByFilter = useMemo<Record<DietaryFilter, RankedPopularItem[]>>(
        () => ({
            all: rankedItems,
            veg: rankedItems.filter(({ product }) => product.isVeg === true),
            'non-veg': rankedItems.filter(({ product }) => product.isVeg === false),
        }),
        [rankedItems]
    );

    return (
        <section
            id="popular"
            aria-labelledby="popular-heading"
            className="border-y border-orange-100/80 bg-gradient-to-b from-orange-50/80 via-amber-50/40 to-background">
            <div className="container py-16">
                <Tabs defaultValue="all">
                    <div className="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
                        <div className="max-w-xl">
                            <span className="inline-flex items-center gap-1.5 rounded-full border border-orange-200/80 bg-white/90 px-3.5 py-1 text-xs font-bold uppercase tracking-wider text-primary shadow-sm">
                                <Flame className="h-3.5 w-3.5 fill-primary/20" />
                                Crowd Favorites
                            </span>
                            <h2
                                id="popular-heading"
                                className="mt-3 text-3xl font-black tracking-tight text-foreground sm:text-4xl">
                                Popular Items
                            </h2>
                            <p className="mt-2 text-sm text-muted-foreground sm:text-base">
                                The pizzas our customers keep coming back for — handpicked and baked fresh every time.
                            </p>
                        </div>

                        <div className="flex flex-wrap items-center gap-3">
                            <TabsList className="h-auto border border-orange-300 bg-white p-1">
                                {FILTER_OPTIONS.map((option) => (
                                    <TabsTrigger
                                        key={option.value}
                                        value={option.value}
                                        className="text-md data-[state=active]:bg-primary data-[state=active]:text-white">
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
                            <PopularItemsGrid
                                items={itemsByFilter[option.value]}
                                filter={option.value}
                            />
                        </TabsContent>
                    ))}
                </Tabs>
            </div>
        </section>
    );
};
