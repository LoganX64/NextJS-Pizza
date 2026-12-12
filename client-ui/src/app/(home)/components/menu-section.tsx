'use client';

import { useMemo, useState } from 'react';
import Image from 'next/image';

import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { beverages, products, type Product } from '@/data/menu';
import { cn } from '@/lib/utils';
import { ProductCard } from './ProductCard';
import { SimpleProductCard } from './simple-product-card';

type CategoryValue =
    | 'all'
    | 'classic'
    | 'veg'
    | 'non-veg'
    | 'special'
    | 'beverages'
    | 'desserts';

type Category = {
    value: CategoryValue;
    label: string;
    image: string;
};

// Dummy placeholders for icons we do not have yet — replace these files later.
const CATEGORIES: Category[] = [
    { value: 'all', label: 'All', image: '/icon/pizza-slice.png' },
    { value: 'classic', label: 'Classic', image: '/icon/pizza.png' },
    { value: 'veg', label: 'Veg Pizza', image: '/icon/basil-leaf.png' },
    { value: 'non-veg', label: 'Non-Veg', image: '/icon/chili.png' },
    { value: 'special', label: 'Special', image: '/icon/star.png' },
    { value: 'beverages', label: 'Beverages', image: '/icon/beverages.png' },
    { value: 'desserts', label: 'Desserts', image: '/icon/desserts.png' },
];

const CLASSIC_IDS = [
    'margherita',
    'pepperoni',
    'farmhouse',
    'four-cheese',
    'hawaiian',
    'sicilian',
];

const SPECIAL_IDS = [
    'margherita',
    'pepperoni',
    'bbq-chicken',
    'paneer-tikka',
    'veggie-supreme',
    'pesto-chicken',
];

type SortValue = 'popular' | 'price-asc' | 'price-desc' | 'name';

const SORT_OPTIONS: { value: SortValue; label: string }[] = [
    { value: 'popular', label: 'Popular First' },
    { value: 'price-asc', label: 'Price: Low to High' },
    { value: 'price-desc', label: 'Price: High to Low' },
    { value: 'name', label: 'Name: A to Z' },
];

const beverageIds = new Set(beverages.map((beverage) => beverage.id));

const getItems = (category: CategoryValue): Product[] => {
    switch (category) {
        case 'all':
            return [...products, ...beverages];
        case 'classic':
            return products.filter((product) => CLASSIC_IDS.includes(product.id));
        case 'veg':
            return products.filter((product) => product.isVeg);
        case 'non-veg':
            return products.filter((product) => product.isVeg === false);
        case 'special':
            return products.filter((product) => SPECIAL_IDS.includes(product.id));
        case 'beverages':
            return beverages;
        case 'desserts':
            return [];
    }
};

const sortItems = (items: Product[], sort: SortValue): Product[] => {
    switch (sort) {
        case 'price-asc':
            return [...items].sort((a, b) => a.price - b.price);
        case 'price-desc':
            return [...items].sort((a, b) => b.price - a.price);
        case 'name':
            return [...items].sort((a, b) => a.name.localeCompare(b.name));
        case 'popular':
        default:
            return items;
    }
};

export const MenuSection = () => {
    const [category, setCategory] = useState<CategoryValue>('all');
    const [sort, setSort] = useState<SortValue>('popular');

    const items = useMemo(
        () => sortItems(getItems(category), sort),
        [category, sort]
    );

    const activeCategory = CATEGORIES.find((item) => item.value === category);

    return (
        <section
            id="menu"
            aria-labelledby="menu-heading"
            className="scroll-mt-24 bg-background pb-12 sm:pb-16"
        >
            <div className="container">
                {/* Category card overlapping the hero video */}
                <div className="relative z-20 -mt-16 sm:-mt-20 lg:-mt-24">
                    <div className="rounded-2xl bg-[#fdf7ec] p-2 shadow-[inset_0_2px_4px_rgb(0_0_0_/_0.05)] sm:rounded-3xl sm:p-3">
                        <div
                            role="tablist"
                            aria-label="Menu categories"
                            className="scrollbar-hide flex items-stretch overflow-x-auto"
                        >
                            {CATEGORIES.map((item, index) => {
                                const isActive = item.value === category;

                                return (
                                    <button
                                        key={item.value}
                                        type="button"
                                        role="tab"
                                        aria-selected={isActive}
                                        onClick={() => setCategory(item.value)}
                                        className={cn(
                                            'group relative flex min-w-[86px] flex-1 items-center justify-center px-1.5 py-2 transition-colors sm:min-w-[104px] sm:px-2 sm:py-2.5'
                                        )}
                                    >
                                        {index > 0 && (
                                            <span
                                                aria-hidden="true"
                                                className="absolute left-0 top-1/2 h-[74px] w-px -translate-y-1/2 bg-[#eadbc4] sm:h-20"
                                            />
                                        )}
                                        <span
                                            className={cn(
                                                'flex h-[74px] w-[86px] flex-col items-center justify-center gap-1 rounded-xl px-1 transition-colors sm:h-20 sm:w-24 sm:gap-1.5',
                                                isActive
                                                    ? 'bg-primary text-primary-foreground shadow-sm'
                                                    : 'text-foreground group-hover:text-primary'
                                            )}
                                        >
                                            <span className="flex h-10 w-[41px] items-center justify-center sm:h-12 sm:w-[49px]">
                                                <Image
                                                    src={item.image}
                                                    alt=""
                                                    width={48}
                                                    height={48}
                                                    className="h-full w-full object-contain"
                                                />
                                            </span>
                                            <span
                                                className={cn(
                                                    'text-[11px] font-bold leading-tight sm:text-xs',
                                                    isActive
                                                        ? 'text-primary-foreground'
                                                        : 'text-foreground'
                                                )}
                                            >
                                                {item.label}
                                            </span>
                                        </span>
                                    </button>
                                );
                            })}
                        </div>
                    </div>
                </div>

                {/* Heading + sort */}
                <div className="mt-10 flex flex-col gap-5 sm:mt-12 sm:flex-row sm:items-center sm:justify-between">
                    <div className="flex items-center gap-3">
                        <span aria-hidden="true" className="h-0.5 w-9 rounded-full bg-primary" />
                        <h2
                            id="menu-heading"
                            className="font-display text-3xl font-bold tracking-tight text-foreground sm:text-4xl"
                        >
                            Our Menu
                        </h2>
                    </div>

                    <div className="flex items-center gap-2 self-start sm:self-auto">
                        <span className="text-sm font-medium text-muted-foreground">
                            Sort by:
                        </span>
                        <Select value={sort} onValueChange={(value) => setSort(value as SortValue)}>
                            <SelectTrigger className="h-10 w-[190px] rounded-full border-border bg-white px-4 text-sm font-medium">
                                <SelectValue />
                            </SelectTrigger>
                            <SelectContent align="end">
                                {SORT_OPTIONS.map((option) => (
                                    <SelectItem key={option.value} value={option.value}>
                                        {option.label}
                                    </SelectItem>
                                ))}
                            </SelectContent>
                        </Select>
                    </div>
                </div>

                {/* Menu grid */}
                {items.length > 0 ? (
                    <div className="mt-8 grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                        {items.map((item) =>
                            beverageIds.has(item.id) ? (
                                <SimpleProductCard
                                    key={item.id}
                                    product={item}
                                    category="beverage"
                                />
                            ) : (
                                <ProductCard key={item.id} product={item} />
                            )
                        )}
                    </div>
                ) : (
                    <div className="mt-8 rounded-2xl border border-dashed border-border bg-white/70 p-10 text-center text-sm text-muted-foreground">
                        No {activeCategory?.label.toLowerCase()} on the menu yet.
                    </div>
                )}
            </div>
        </section>
    );
};
