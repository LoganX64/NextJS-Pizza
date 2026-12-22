'use client';

import React, { useEffect, useMemo, useState } from 'react';
import { usePathname, useRouter } from 'next/navigation';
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
import { LoginRequiredError, useCart } from '@/components/providers/cart-provider';
import { useSession } from '@/components/providers/session-provider';
import { endpoints } from '@/lib/api';
import type { Product, ProductDetail, Topping } from '@/lib/api/types';
import { getErrorMessage, isApiErrorCode } from '@/lib/errors';
import { formatPaise } from '@/lib/format';
import { ToppingsList } from './topping-list';

const MAX_TOPPINGS = 10;

type PizzaCustomizeDialogProps = {
    product: Product;
    children: React.ReactNode;
};

/**
 * Shared product customization modal (size, crust and optional toppings for
 * pizzas). Options come from `GET /menu/products/:slug`; displayed prices are
 * a preview only and the server re-prices the cart line.
 */
export const PizzaCustomizeDialog = ({ product, children }: PizzaCustomizeDialogProps) => {
    const router = useRouter();
    const pathname = usePathname();
    const { isAuthenticated } = useSession();
    const { addItem, refresh } = useCart();

    const [open, setOpen] = useState(false);
    const [detail, setDetail] = useState<ProductDetail | null>(null);
    const [loading, setLoading] = useState(false);
    const [loadError, setLoadError] = useState('');
    const [reloadKey, setReloadKey] = useState(0);
    const [size, setSize] = useState('');
    const [crust, setCrust] = useState('');
    const [selectedToppings, setSelectedToppings] = useState<Topping[]>([]);
    const [error, setError] = useState('');
    const [submitting, setSubmitting] = useState(false);

    useEffect(() => {
        if (!open) return;
        let cancelled = false;

        setDetail(null);
        setLoadError('');
        setSize('');
        setCrust('');
        setSelectedToppings([]);
        setError('');
        setLoading(true);

        endpoints.catalog
            .getProduct(product.slug)
            .then((next) => {
                if (cancelled) return;
                setDetail(next);
                const activeSizes = (next.customization?.sizes ?? []).filter(
                    (option) => option.isActive !== false
                );
                const activeCrusts = (next.customization?.crusts ?? []).filter(
                    (option) => option.isActive !== false
                );
                if (activeSizes.length === 1) setSize(activeSizes[0].slug);
                if (activeCrusts.length === 1) setCrust(activeCrusts[0].slug);
            })
            .catch((err) => {
                if (cancelled) return;
                setLoadError(getErrorMessage(err, 'Unable to load product details.'));
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });

        return () => {
            cancelled = true;
        };
    }, [open, product.slug, reloadKey]);

    const isPizza = (detail?.categoryType ?? product.categoryType) === 'pizza';
    const displayName = detail?.name ?? product.name;
    const displayDescription = detail?.description ?? product.description;
    const displayImage = detail?.imageUrl ?? product.imageUrl;
    const displayIsVeg = detail?.isVeg ?? product.isVeg;
    const basePricePaise = detail?.basePricePaise ?? product.basePricePaise;
    const isUnavailable = detail ? !detail.isAvailable : !product.isAvailable;

    const sizes = useMemo(
        () =>
            [...(detail?.customization?.sizes ?? [])]
                .filter((option) => option.isActive !== false)
                .sort((a, b) => (a.sortOrder ?? 0) - (b.sortOrder ?? 0)),
        [detail]
    );

    const crusts = useMemo(
        () =>
            [...(detail?.customization?.crusts ?? [])]
                .filter((option) => option.isActive !== false)
                .sort((a, b) => (a.sortOrder ?? 0) - (b.sortOrder ?? 0)),
        [detail]
    );

    const toppings = useMemo(() => {
        const all = detail?.customization?.toppings ?? [];
        const allowed = detail?.allowedToppingIds;
        const restrict = Array.isArray(allowed) && allowed.length > 0;
        return [...all]
            .filter((topping) => topping.isAvailable)
            .filter(
                (topping) =>
                    !restrict || allowed.includes(topping.id) || allowed.includes(topping.slug)
            )
            .sort((a, b) => (a.sortOrder ?? 0) - (b.sortOrder ?? 0));
    }, [detail]);

    const selectedSize = sizes.find((option) => option.slug === size);
    const selectedCrust = crusts.find((option) => option.slug === crust);
    const toppingsPrice = selectedToppings.reduce((total, topping) => total + topping.pricePaise, 0);
    const totalPricePaise =
        basePricePaise +
        (selectedSize?.priceDeltaPaise ?? 0) +
        (selectedCrust?.priceDeltaPaise ?? 0) +
        toppingsPrice;

    const handleCheckboxCheck = (topping: Topping) => {
        if (!topping.isAvailable) return;
        setError('');
        setSelectedToppings((prev) => {
            const isAlreadySelected = prev.some((item) => item.id === topping.id);
            if (isAlreadySelected) {
                return prev.filter((item) => item.id !== topping.id);
            }
            if (prev.length >= MAX_TOPPINGS) {
                setError(`You can add up to ${MAX_TOPPINGS} toppings.`);
                return prev;
            }
            return [...prev, topping];
        });
    };

    const redirectToLogin = () => {
        setOpen(false);
        router.push(`/login?next=${encodeURIComponent(pathname || '/')}`);
    };

    const handleAddToCart = async () => {
        if (!detail || isUnavailable) return;

        if (!isAuthenticated) {
            redirectToLogin();
            return;
        }

        if (isPizza) {
            if (!size || !crust) {
                const missingFields = [!size && 'size', !crust && 'crust'].filter(Boolean).join(' and ');
                setError(`Please select a ${missingFields}.`);
                return;
            }
        }

        setError('');
        setSubmitting(true);

        try {
            await addItem({
                productId: detail.id,
                size: isPizza ? size : null,
                crust: isPizza ? crust : null,
                toppingIds: isPizza ? selectedToppings.map((topping) => topping.id) : [],
                quantity: 1,
            });
            setOpen(false);
        } catch (err) {
            if (err instanceof LoginRequiredError) {
                redirectToLogin();
                return;
            }
            if (isApiErrorCode(err, 'PRODUCT_UNAVAILABLE')) {
                await refresh();
                setError('Some options are no longer available. Your cart has been refreshed.');
                return;
            }
            setError(getErrorMessage(err, 'Unable to add this item to your cart.'));
        } finally {
            setSubmitting(false);
        }
    };

    const addDisabled = loading || submitting || isUnavailable || !detail;

    return (
        <Dialog open={open} onOpenChange={setOpen}>
            <DialogTrigger asChild>{children}</DialogTrigger>
            <DialogContent className="inset-x-0 bottom-0 left-0 top-auto flex max-h-[92dvh] w-full max-w-none translate-x-0 translate-y-0 flex-col gap-0 overflow-hidden rounded-b-none rounded-t-2xl border-x-0 border-b-0 bg-background p-0 data-[state=closed]:zoom-out-100 data-[state=open]:zoom-in-100 data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom sm:rounded-b-none sm:rounded-t-2xl md:inset-auto md:left-[50%] md:top-[50%] md:max-h-[90vh] md:w-[calc(100%-2rem)] md:max-w-4xl md:-translate-x-1/2 md:-translate-y-1/2 md:flex-row md:rounded-xl md:border md:data-[state=closed]:zoom-out-95 md:data-[state=open]:zoom-in-95 md:data-[state=closed]:slide-out-to-left-1/2 md:data-[state=closed]:slide-out-to-top-[48%] md:data-[state=open]:slide-in-from-left-1/2 md:data-[state=open]:slide-in-from-top-[48%]">
                <DialogTitle className="sr-only">{displayName}</DialogTitle>
                <DialogDescription className="sr-only">
                    Choose the size, crust and extra toppings for {displayName}.
                </DialogDescription>

                {/* Desktop image column */}
                <div className="hidden bg-white p-6 md:flex md:w-[36%] md:shrink-0 md:items-center md:justify-center">
                    <ProductImage
                        src={displayImage}
                        alt={displayName}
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
                            src={displayImage}
                            alt={displayName}
                            size={68}
                            className="shrink-0 object-contain"
                        />
                        <div className="min-w-0 flex-1">
                            <div className="mb-1 flex flex-wrap items-center gap-2">
                                <DietaryBadge isVeg={displayIsVeg ?? undefined} />
                            </div>
                            <h3 className="truncate text-lg font-bold leading-snug">{displayName}</h3>
                            <p className="mt-0.5 line-clamp-2 text-xs leading-snug text-muted-foreground">
                                {displayDescription}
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
                                <DietaryBadge isVeg={displayIsVeg ?? undefined} />
                            </div>
                            <h3 className="text-xl font-bold">{displayName}</h3>
                            <p className="mt-1 text-sm text-muted-foreground">{displayDescription}</p>
                        </div>

                        {loading && (
                            <div className="mt-6 space-y-3" aria-busy="true">
                                <div className="h-4 w-32 animate-pulse rounded bg-muted" />
                                <div className="grid grid-cols-3 gap-3">
                                    <div className="h-16 animate-pulse rounded-lg bg-muted" />
                                    <div className="h-16 animate-pulse rounded-lg bg-muted" />
                                    <div className="h-16 animate-pulse rounded-lg bg-muted" />
                                </div>
                                <div className="h-4 w-28 animate-pulse rounded bg-muted" />
                                <div className="grid grid-cols-2 gap-3">
                                    <div className="h-16 animate-pulse rounded-lg bg-muted" />
                                    <div className="h-16 animate-pulse rounded-lg bg-muted" />
                                </div>
                            </div>
                        )}

                        {!loading && loadError && (
                            <div className="mt-5 rounded-lg border border-destructive/30 bg-red-50/60 p-4 text-sm text-destructive">
                                <p>{loadError}</p>
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    className="mt-3"
                                    onClick={() => setReloadKey((key) => key + 1)}>
                                    Try again
                                </Button>
                            </div>
                        )}

                        {!loading && !loadError && detail && isUnavailable && (
                            <div className="mt-5 rounded-lg border border-amber-300 bg-amber-50 p-4 text-sm text-amber-900">
                                This item is currently unavailable. Please choose something else from the menu.
                            </div>
                        )}

                        {!loading && !loadError && detail && !isUnavailable && (
                            <>
                                {isPizza ? (
                                    <>
                                        <div>
                                            <h4 className="text-sm font-semibold sm:text-base md:mt-5">
                                                Choose the size <span className="text-primary">*</span>
                                            </h4>
                                            <RadioGroup
                                                value={size}
                                                onValueChange={(value) => {
                                                    setSize(value);
                                                    setError('');
                                                }}
                                                className="mt-2 grid grid-cols-3 gap-2 sm:gap-3">
                                                {sizes.map((option) => (
                                                    <div key={option.slug}>
                                                        <RadioGroupItem
                                                            value={option.slug}
                                                            id={`${product.id}-size-${option.slug}`}
                                                            className="peer sr-only"
                                                            aria-label={option.label}
                                                        />
                                                        <Label
                                                            htmlFor={`${product.id}-size-${option.slug}`}
                                                            className="flex min-h-[56px] cursor-pointer flex-col items-center justify-center gap-0.5 rounded-lg border border-border bg-white p-2 text-xs font-medium transition-colors hover:bg-accent/50 peer-data-[state=checked]:border-primary peer-data-[state=checked]:bg-red-50/50 peer-data-[state=checked]:ring-1 peer-data-[state=checked]:ring-primary sm:min-h-[60px] sm:p-2.5 sm:text-sm [&:has([data-state=checked])]:border-primary">
                                                            {option.label}
                                                            {option.priceDeltaPaise > 0 && (
                                                                <span className="text-[11px] font-normal text-muted-foreground sm:text-xs">
                                                                    +{formatPaise(option.priceDeltaPaise)}
                                                                </span>
                                                            )}
                                                        </Label>
                                                    </div>
                                                ))}
                                            </RadioGroup>
                                            {sizes.length === 0 && (
                                                <p className="mt-2 text-xs text-muted-foreground">
                                                    No sizes are available right now.
                                                </p>
                                            )}
                                        </div>

                                        <div>
                                            <h4 className="mt-4 text-sm font-semibold sm:mt-5 sm:text-base">
                                                Choose the crust <span className="text-primary">*</span>
                                            </h4>
                                            <RadioGroup
                                                value={crust}
                                                onValueChange={(value) => {
                                                    setCrust(value);
                                                    setError('');
                                                }}
                                                className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-3 sm:gap-3">
                                                {crusts.map((option) => (
                                                    <div key={option.slug}>
                                                        <RadioGroupItem
                                                            value={option.slug}
                                                            id={`${product.id}-crust-${option.slug}`}
                                                            className="peer sr-only"
                                                            aria-label={option.label}
                                                        />
                                                        <Label
                                                            htmlFor={`${product.id}-crust-${option.slug}`}
                                                            className="flex min-h-[56px] cursor-pointer flex-col items-center justify-center gap-0.5 rounded-lg border border-border bg-white p-2 text-xs font-medium transition-colors hover:bg-accent/50 peer-data-[state=checked]:border-primary peer-data-[state=checked]:bg-red-50/50 peer-data-[state=checked]:ring-1 peer-data-[state=checked]:ring-primary sm:min-h-[60px] sm:p-2.5 sm:text-sm [&:has([data-state=checked])]:border-primary">
                                                            {option.label}
                                                            {option.priceDeltaPaise > 0 && (
                                                                <span className="text-[11px] font-normal text-muted-foreground sm:text-xs">
                                                                    +{formatPaise(option.priceDeltaPaise)}
                                                                </span>
                                                            )}
                                                        </Label>
                                                    </div>
                                                ))}
                                            </RadioGroup>
                                            {crusts.length === 0 && (
                                                <p className="mt-2 text-xs text-muted-foreground">
                                                    No crusts are available right now.
                                                </p>
                                            )}
                                        </div>

                                        <ToppingsList
                                            toppings={toppings}
                                            selectedToppings={selectedToppings}
                                            handleCheckboxCheck={handleCheckboxCheck}
                                            maxReached={selectedToppings.length >= MAX_TOPPINGS}
                                        />
                                    </>
                                ) : (
                                    <div className="mt-4 rounded-lg bg-muted/70 p-3 text-xs text-muted-foreground sm:mt-5">
                                        This item is ready to add as-is.
                                    </div>
                                )}

                                <div className="mt-4 rounded-lg bg-muted/70 p-3 text-xs sm:mt-5">
                                    <div className="flex justify-between">
                                        <span>Base price</span>
                                        <span>{formatPaise(basePricePaise)}</span>
                                    </div>
                                    {(selectedSize?.priceDeltaPaise ?? 0) > 0 && (
                                        <div className="mt-1 flex justify-between">
                                            <span>Size ({selectedSize?.label})</span>
                                            <span>+{formatPaise(selectedSize?.priceDeltaPaise ?? 0)}</span>
                                        </div>
                                    )}
                                    {(selectedCrust?.priceDeltaPaise ?? 0) > 0 && (
                                        <div className="mt-1 flex justify-between">
                                            <span>Crust ({selectedCrust?.label})</span>
                                            <span>+{formatPaise(selectedCrust?.priceDeltaPaise ?? 0)}</span>
                                        </div>
                                    )}
                                    {toppingsPrice > 0 && (
                                        <div className="mt-1 flex justify-between">
                                            <span>Toppings ({selectedToppings.length})</span>
                                            <span>+{formatPaise(toppingsPrice)}</span>
                                        </div>
                                    )}
                                    <div className="mt-2 flex justify-between border-t border-border pt-2 text-sm font-bold">
                                        <span>Total</span>
                                        <span>{formatPaise(totalPricePaise)}</span>
                                    </div>
                                </div>
                            </>
                        )}
                    </div>

                    {/* Sticky bottom CTA bar */}
                    <div className="shrink-0 border-t border-stone-200/70 bg-white px-4 py-3.5 sm:px-5 md:border-t-0 md:bg-transparent md:px-6 md:pb-6 md:pt-2">
                        {error && (
                            <p role="alert" className="mb-2 text-xs font-medium text-destructive">{error}</p>
                        )}
                        <div className="flex items-center justify-between gap-4">
                            <div>
                                <span className="block text-[11px] font-medium uppercase tracking-wide text-muted-foreground md:hidden">
                                    Total
                                </span>
                                <span className="text-lg font-black md:font-bold">
                                    {formatPaise(totalPricePaise)}
                                </span>
                            </div>
                            <Button
                                onClick={handleAddToCart}
                                disabled={addDisabled}
                                className="h-11 rounded-full px-6 text-sm font-bold shadow-sm md:h-9 md:rounded-full md:px-4 md:font-semibold md:shadow-none">
                                <ShoppingBasket />
                                <span className="ml-2">
                                    {submitting ? 'Adding…' : isUnavailable ? 'Unavailable' : 'Add to cart'}
                                </span>
                            </Button>
                        </div>
                    </div>
                </div>
            </DialogContent>
        </Dialog>
    );
};
