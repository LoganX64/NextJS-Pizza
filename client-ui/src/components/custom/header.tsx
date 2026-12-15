'use client';

import React from 'react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { ChevronDown, Home, ShoppingCart, User } from 'lucide-react';

import { Button } from '../ui/button';
import { useCartCount } from '@/hooks/use-cart-count';
import { cn } from '@/lib/utils';
import LoginHeader from './login-header';
import Logo from './logo';

const secondaryLinks = [
    { label: 'Menu', href: '/#menu' },
    { label: 'Orders', href: '/orders' },
    { label: 'About Us', href: '/about' },
    { label: 'Contact', href: '/contact' },
];

const accountRoutes = ['/orders', '/profile'];

const Header = () => {
    const cartCount = useCartCount();
    const pathname = usePathname();
    const isHome = pathname === '/';
    const isAccountPage = accountRoutes.includes(pathname);

    if (pathname === '/login') {
        return <LoginHeader />;
    }

    return (
        <header className="relative z-30 -mb-8 bg-cream">
            {isAccountPage && (
                <svg
                    aria-hidden="true"
                    viewBox="0 0 220 40"
                    preserveAspectRatio="none"
                    className="pointer-events-none absolute -bottom-4 right-0 z-0 hidden h-10 w-[220px] sm:block"
                >
                    <path d="M220 0 C165 24 110 34 20 18" fill="none" stroke="#2f7d4f" strokeWidth="7" />
                    <path d="M220 7 C165 30 110 39 20 24" fill="none" stroke="#fffdf7" strokeWidth="7" />
                    <path d="M220 14 C165 36 110 44 20 30" fill="none" stroke="#b11a12" strokeWidth="7" />
                </svg>
            )}
            <nav className="container relative z-10 flex h-16 items-center justify-between gap-3 sm:h-20 lg:h-[88px]">
                <div
                    aria-hidden="true"
                    className="pointer-events-none absolute left-4 top-full z-0 h-4 w-[190px] sm:h-5 sm:w-[250px] lg:h-6 lg:w-[300px]">
                    <svg
                        viewBox="0 0 300 24"
                        preserveAspectRatio="none"
                        className="h-full w-full fill-cream">
                        <path d="M0 0 C34 0 42 24 84 24 C126 24 142 0 210 0 H300 V0 H0 Z" />
                    </svg>
                </div>
                {/* Logo, divider and tagline */}
                <div className="relative z-10 flex shrink-0 items-center gap-3 sm:gap-4 lg:gap-5">
                    <Link href="/" aria-label="Pizzaiolo home" className="shrink-0">
                        <Logo priority className="h-20 w-auto translate-y-1 sm:h-24 lg:h-[108px] lg:translate-y-3" />
                    </Link>
                    <span
                        aria-hidden="true"
                        className="hidden h-9 w-px bg-foreground/20 sm:block lg:h-11"
                    />
                    <p className="hidden font-serif text-[13px] italic leading-[1.15] tracking-tight text-basil sm:block lg:text-[15px]">
                        Crafted with Passion,
                        <br />
                        Baked with Tradition.
                    </p>
                </div>

                {/* Desktop navigation */}
                <div className="hidden items-center gap-5 lg:flex xl:gap-7">
                    <Link
                        href="/"
                        aria-current={isHome ? 'page' : undefined}
                        className={cn(
                            'inline-flex items-center gap-2 rounded-xl px-4 py-2 text-sm font-bold transition-colors sm:px-5',
                            isHome
                                ? 'bg-primary text-primary-foreground shadow-sm'
                                : 'text-foreground hover:bg-primary/10 hover:text-primary'
                        )}>
                        <Home className="h-4 w-4" aria-hidden="true" />
                        Home
                    </Link>

                    {secondaryLinks.map(({ label, href }) => {
                        const isActive = pathname === href;
                        const isOrders = href === '/orders';

                        return (
                            <Link
                                key={label}
                                href={href}
                                aria-current={isActive ? 'page' : undefined}
                                className={cn(
                                    'inline-flex items-center gap-1 text-sm font-semibold transition-colors hover:text-primary',
                                    isActive && isOrders &&
                                        'rounded-xl bg-primary px-5 py-2 font-bold text-primary-foreground shadow-sm hover:text-primary-foreground',
                                    isActive && !isOrders && 'text-primary',
                                    !isActive && 'text-foreground'
                                )}>
                                {label}
                                {label === 'Menu' && (
                                    <ChevronDown className="h-4 w-4" aria-hidden="true" />
                                )}
                            </Link>
                        );
                    })}
                </div>

                {/* Cart and login */}
                <div className="flex shrink-0 items-center gap-3 sm:gap-4">
                    <Link
                        href="/cart"
                        aria-label={`Cart (${cartCount} items)`}
                        className="relative hidden items-center p-1 text-foreground transition-colors hover:text-primary md:inline-flex">
                        <ShoppingCart className="h-5 w-5 fill-current stroke-[1.5] sm:h-6 sm:w-6" />
                        {cartCount > 0 && (
                            <span className="absolute -right-1.5 -top-1.5 flex h-4 min-w-[16px] items-center justify-center rounded-full bg-primary px-1 text-[10px] font-bold leading-none text-primary-foreground">
                                {cartCount}
                            </span>
                        )}
                    </Link>

                    {isAccountPage ? (
                        <Link
                            href="/profile"
                            className="flex items-center gap-2 rounded-full text-foreground transition-opacity hover:opacity-80">
                            <span className="flex h-9 w-9 items-center justify-center rounded-full bg-primary font-display text-lg leading-none text-primary-foreground">
                                J
                            </span>
                            <span className="hidden text-sm font-bold sm:inline">Jitin K</span>
                            <ChevronDown className="hidden h-4 w-4 sm:inline" aria-hidden="true" />
                        </Link>
                    ) : (
                        <Button
                            asChild
                            size="sm"
                            className="h-9 rounded-xl bg-primary px-3 text-sm font-bold text-primary-foreground hover:bg-primary/90 sm:h-10 sm:px-5">
                            <Link href="/login">
                                <User className="h-4 w-4" aria-hidden="true" />
                                Login
                            </Link>
                        </Button>
                    )}
                </div>
            </nav>
        </header>
    );
};

export default Header;
