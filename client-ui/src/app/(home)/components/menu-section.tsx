'use client';

import { useEffect, useState } from 'react';
import Image from 'next/image';
import Link from 'next/link';
import { ArrowRight } from 'lucide-react';

import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { Button } from '@/components/ui/button';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { endpoints } from '@/lib/api';
import type { Category, PageMeta, Product } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';
import { cn } from '@/lib/utils';
import { ProductCard } from './ProductCard';
import { SimpleProductCard } from './simple-product-card';

const FALLBACK_CATEGORIES: Category[] = [
    { id: 'all', slug: 'all', name: 'All', imageUrl: '/icons/category/all.png', sortOrder: 0, kind: 'dynamic', isActive: true },
    { id: 'classic', slug: 'classic', name: 'Classic', imageUrl: '/icons/category/classic.png', sortOrder: 1, kind: 'curated', isActive: true },
    { id: 'veg', slug: 'veg', name: 'Veg Pizza', imageUrl: '/icons/category/veg.png', sortOrder: 2, kind: 'dynamic', isActive: true },
    { id: 'non-veg', slug: 'non-veg', name: 'Non-Veg', imageUrl: '/icons/category/non-veg.png', sortOrder: 3, kind: 'dynamic', isActive: true },
    { id: 'special', slug: 'special', name: 'Special', imageUrl: '/icons/category/special.png', sortOrder: 4, kind: 'curated', isActive: true },
    { id: 'beverages', slug: 'beverages', name: 'Beverages', imageUrl: '/icons/orange-juice.png', sortOrder: 5, kind: 'dynamic', isActive: true },
    { id: 'desserts', slug: 'desserts', name: 'Desserts', imageUrl: '/icons/cheesecake.png', sortOrder: 6, kind: 'dynamic', isActive: true },
];

function fallbackImageForCategory(slug: string): string {
    const match = FALLBACK_CATEGORIES.find((category) => category.slug === slug);
    return match?.imageUrl || '/icons/category/all.png';
}

type SortValue = 'popular' | 'price_asc' | 'price_desc' | 'name';

const SORT_OPTIONS: { value: SortValue; label: string }[] = [
    { value: 'popular', label: 'Popular First' },
    { value: 'price_asc', label: 'Price: Low to High' },
    { value: 'price_desc', label: 'Price: High to Low' },
    { value: 'name', label: 'Name: A to Z' },
];

const PAGE_LIMIT = 100;

export const MenuSection = () => {
    const { config } = useSiteConfig();
    const [categories, setCategories] = useState<Category[]>(FALLBACK_CATEGORIES);
    const [category, setCategory] = useState('all');
    const [sort, setSort] = useState<SortValue>('popular');
    const [products, setProducts] = useState<Product[]>([]);
    const [meta, setMeta] = useState<PageMeta | null>(null);
    const [loading, setLoading] = useState(true);
    const [loadingMore, setLoadingMore] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [reloadKey, setReloadKey] = useState(0);

    useEffect(() => {
        let cancelled = false;

        endpoints.catalog
            .listCategories()
            .then((response) => {
                if (cancelled) return;
                const active = [...(response.data ?? [])]
                    .filter((item) => item.isActive !== false)
                    .sort((a, b) => a.sortOrder - b.sortOrder);
                if (active.length > 0) setCategories(active);
            })
            .catch(() => {
                // Keep the fallback tabs; the products fetch shows the API error.
            });

        return () => {
            cancelled = true;
        };
    }, [reloadKey]);

    useEffect(() => {
        let cancelled = false;
        setLoading(true);
        setError(null);

        endpoints.catalog
            .listProducts({
                category,
                sort,
                availableOnly: false,
                page: 1,
                limit: PAGE_LIMIT,
            })
            .then((response) => {
                if (cancelled) return;
                setProducts(response.data ?? []);
                setMeta(response.meta ?? null);
            })
            .catch((err) => {
                if (cancelled) return;
                setProducts([]);
                setMeta(null);
                setError(getErrorMessage(err, 'Unable to load the menu. Please try again.'));
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });

        return () => {
            cancelled = true;
        };
    }, [category, sort, reloadKey]);

    const handleLoadMore = async () => {
        if (!meta || meta.page >= meta.totalPages || loadingMore) return;
        setLoadingMore(true);
        setError(null);
        try {
            const response = await endpoints.catalog.listProducts({
                category,
                sort,
                availableOnly: false,
                page: meta.page + 1,
                limit: meta.limit || PAGE_LIMIT,
            });
            setProducts((prev) => [...prev, ...(response.data ?? [])]);
            setMeta(response.meta ?? null);
        } catch (err) {
            setError(getErrorMessage(err, 'Unable to load more products. Please try again.'));
        } finally {
            setLoadingMore(false);
        }
    };

    const activeCategory = categories.find((item) => item.slug === category);
    const activeCategoryLabel = activeCategory?.name ?? 'menu';

    return (
        <section
            id="menu"
            aria-labelledby="menu-heading"
            className="scroll-mt-24 bg-cream pb-12 sm:pb-16"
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
                            {categories.map((item, index) => {
                                const isActive = item.slug === category;
                                const image = item.imageUrl || fallbackImageForCategory(item.slug);

                                return (
                                    <button
                                        key={item.slug}
                                        type="button"
                                        role="tab"
                                        aria-selected={isActive}
                                        onClick={() => setCategory(item.slug)}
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
                                            <span className="relative flex h-10 w-[41px] items-center justify-center sm:h-12 sm:w-[49px]">
                                                <Image
                                                    src={image}
                                                    alt=""
                                                    fill
                                                    unoptimized={/^https?:\/\//i.test(image)}
                                                    sizes="(min-width: 640px) 49px, 41px"
                                                    className="object-contain"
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
                                                {item.name}
                                            </span>
                                        </span>
                                    </button>
                                );
                            })}
                        </div>
                    </div>
                </div>

                {!config.isAcceptingOrders && (
                    <div
                        role="status"
                        className="mt-8 rounded-2xl border border-amber-300 bg-amber-50 px-5 py-4 text-sm font-medium text-amber-900"
                    >
                        We&apos;re not accepting orders right now. Please check back during opening hours.
                    </div>
                )}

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
                {loading ? (
                    <div
                        aria-busy="true"
                        aria-label="Loading menu"
                        className="mt-8 grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
                    >
                        {Array.from({ length: 8 }).map((_, index) => (
                            <div
                                key={index}
                                className="flex h-[340px] animate-pulse flex-col items-center rounded-xl border border-border/60 bg-white/70 p-5"
                            >
                                <div className="h-[150px] w-[150px] rounded-full bg-muted" />
                                <div className="mt-6 h-5 w-3/4 rounded bg-muted" />
                                <div className="mt-3 h-4 w-full rounded bg-muted" />
                                <div className="mt-2 h-4 w-2/3 rounded bg-muted" />
                            </div>
                        ))}
                    </div>
                ) : error ? (
                    <div
                        role="alert"
                        className="mt-8 rounded-2xl border border-destructive/30 bg-white/80 p-10 text-center text-sm text-destructive"
                    >
                        <p>{error}</p>
                        <Button
                            type="button"
                            variant="outline"
                            className="mt-4"
                            onClick={() => setReloadKey((key) => key + 1)}
                        >
                            Try again
                        </Button>
                    </div>
                ) : products.length > 0 ? (
                    <>
                        <div className="mt-8 grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                            {products.map((item) =>
                                item.categoryType === 'pizza' ? (
                                    <ProductCard key={item.id} product={item} />
                                ) : (
                                    <SimpleProductCard
                                        key={item.id}
                                        product={item}
                                        category={item.categoryType}
                                    />
                                )
                            )}
                        </div>
                        {meta && meta.page < meta.totalPages && (
                            <div className="mt-8 flex justify-center">
                                <Button
                                    type="button"
                                    variant="outline"
                                    onClick={handleLoadMore}
                                    disabled={loadingMore}
                                    className="rounded-full px-6"
                                >
                                    {loadingMore ? 'Loading…' : 'Load more'}
                                </Button>
                            </div>
                        )}
                    </>
                ) : (
                    <div className="mt-8 rounded-2xl border border-dashed border-border bg-white/70 p-10 text-center text-sm text-muted-foreground">
                        No {activeCategoryLabel.toLowerCase()} on the menu yet.
                    </div>
                )}

                {/* Promo banner */}
                <div className="relative mt-10 min-h-[142px] overflow-hidden rounded-[14px] bg-[linear-gradient(96deg,#103710_0%,#1b4d12_56%,#4e6e22_70%,#cca456_86%,#f2d590_100%)] shadow-[0_8px_24px_-14px_rgba(18,63,38,0.65)] ring-1 ring-white/70 sm:mt-14 sm:min-h-[180px] sm:rounded-2xl lg:min-h-[190px]">
                    <span
                        aria-hidden="true"
                        className="pointer-events-none absolute -left-16 top-1/2 h-64 w-64 -translate-y-1/2 rounded-full bg-[#7fb643]/15 blur-3xl"
                    />

                    {/* Sepia Colosseum panorama behind the rider */}
                    <div
                        aria-hidden="true"
                        className="pointer-events-none absolute inset-y-0 right-0 hidden w-[48%] overflow-hidden lg:block [mask-image:linear-gradient(to_right,transparent,black_32%)] [-webkit-mask-image:linear-gradient(to_right,transparent,black_32%)]"
                    >
                        <Image
                            src="/icons/images/scenes/Sepia Watercolor Colosseum Panorama.png"
                            alt=""
                            fill
                            sizes="48vw"
                            className="object-cover object-right-bottom opacity-95"
                        />
                    </div>

                    {/* Ingredients along the left edge */}
                    <div
                        aria-hidden="true"
                        className="pointer-events-none absolute inset-y-0 left-0 hidden w-48 lg:block"
                    >
                        <Image
                            src="/icons/illustrations/basil.png"
                            alt=""
                            width={235}
                            height={175}
                            className="absolute -left-3 top-1 w-[124px] rotate-[8deg] xl:w-[138px]"
                        />
                        <Image
                            src="/icons/basil.png"
                            alt=""
                            width={172}
                            height={120}
                            className="absolute -left-2 bottom-[25%] z-[1] w-[118px] rotate-[14deg] xl:w-[130px]"
                        />
                        <Image
                            src="/icons/basil-leaf.png"
                            alt=""
                            width={144}
                            height={122}
                            className="absolute -bottom-3 left-12 z-[1] w-[92px] rotate-[16deg] xl:w-[104px]"
                        />
                        <Image
                            src="/icons/illustrations/tomato.png"
                            alt=""
                            width={188}
                            height={150}
                            className="absolute -bottom-2 -left-3 z-[2] w-[132px] xl:w-[144px]"
                        />
                    </div>

                    {/* Basil leaf tucked into the empty space near the bottom */}
                    <Image
                        src="/icons/basil-leaf.png"
                        alt=""
                        width={144}
                        height={122}
                        aria-hidden="true"
                        className="pointer-events-none absolute bottom-1 left-[55%] hidden w-[64px] -rotate-[8deg] lg:block xl:w-[74px]"
                    />

                    {/* Floating basil leaf in top-right sky */}
                    <Image
                        src="/icons/basil-sprig.png"
                        alt=""
                        width={96}
                        height={96}
                        aria-hidden="true"
                        className="pointer-events-none absolute right-7 top-2 z-10 hidden w-8 -scale-x-100 -rotate-[8deg] opacity-95 drop-shadow-sm lg:block xl:right-9 xl:w-9"
                    />

                    <div className="relative flex min-h-[142px] items-center gap-2 py-3 pl-4 pr-3 sm:min-h-[180px] sm:gap-4 sm:py-2 sm:pl-6 lg:min-h-[190px] lg:gap-6 lg:pl-[12.5%] lg:pr-[4%]">
                        <div className="min-w-0 flex-1 origin-left py-2 sm:py-3 lg:max-w-[50%] lg:-rotate-2 lg:py-2">
                            <p className="font-script text-[1.55rem] font-normal leading-[1.05] text-white sm:text-[2.1rem] lg:text-[3.3rem] xl:text-[3.65rem]">
                                <span className="block sm:inline">Good Food.</span>{' '}
                                <span className="block text-[#f7c53b] sm:inline">Great Mood.</span>
                            </p>
                            <p className="mt-1.5 max-w-full text-[11px] leading-snug text-white/90 sm:mt-2 sm:max-w-md sm:text-sm lg:mt-2.5 lg:text-base">
                                Delicious pizza, delivered to your doorstep.
                            </p>
                            <Link
                                href="/#menu"
                                className="mt-3 inline-flex items-center gap-1.5 rounded-full bg-gradient-to-b from-amber-300 to-amber-400 px-4 py-2 text-xs font-bold text-[#175032] shadow-[0_8px_16px_-8px_rgba(0,0,0,0.6)] transition-colors hover:from-amber-200 hover:to-amber-300 lg:hidden"
                            >
                                Order Now
                                <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                            </Link>
                        </div>

                        <Link
                            href="/#menu"
                            className="relative z-10 hidden shrink-0 items-center gap-2 rounded-full bg-gradient-to-b from-[#ffd54f] to-[#f5b727] px-6 py-3 text-sm font-bold text-[#3b2605] shadow-[0_10px_18px_-10px_rgba(0,0,0,0.65)] transition-all hover:-translate-y-0.5 hover:from-[#ffe073] hover:to-[#f7c23b] lg:inline-flex xl:px-7 xl:py-3.5 xl:text-base"
                        >
                            Order Now
                            <ArrowRight className="h-4 w-4" aria-hidden="true" />
                        </Link>

                        <div className="relative -mr-2 shrink-0 self-end pb-1 sm:-mr-2 lg:absolute lg:inset-y-0 lg:right-3 lg:mr-0 lg:flex lg:w-[16%] lg:items-end lg:justify-end lg:pr-4 lg:pb-1">
                            <span
                                aria-hidden="true"
                                className="pointer-events-none absolute bottom-1 right-4 h-2.5 w-[82%] rounded-full bg-stone-950/40 blur-[4px] sm:right-3 lg:right-4"
                            />
                            <Image
                                src="/icons/brand/pizzaiolo-scooter-rider.png"
                                alt="Pizzaiolo delivery rider on a red scooter"
                                width={1170}
                                height={1021}
                                className="relative z-10 h-[82px] w-auto max-w-none drop-shadow-[0_14px_20px_rgba(0,0,0,0.35)] sm:h-[120px] lg:h-[158px] xl:h-[168px]"
                            />
                        </div>
                    </div>
                </div>
            </div>
        </section>
    );
};
