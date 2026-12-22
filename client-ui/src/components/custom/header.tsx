'use client';

import React from 'react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { ChevronDown, Home, ShoppingCart, User } from 'lucide-react';

import { Button } from '../ui/button';
import { useCart } from '@/components/providers/cart-provider';
import { useSession } from '@/components/providers/session-provider';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { getInitials } from '@/lib/format';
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
    const { itemCount: cartCount } = useCart();
    const { user, isAuthenticated } = useSession();
    const { config } = useSiteConfig();
    const pathname = usePathname();
    const isHome = pathname === '/';
    const isAccountPage =
        accountRoutes.includes(pathname) || pathname.startsWith('/orders/');
    const tagline = config.restaurant.tagline || 'Crafted with Passion, Baked with Tradition.';

    if (pathname === '/login' || pathname === '/reset-password') {
        return <LoginHeader />;
    }

    return (
        <header className="relative z-30 -mb-8 bg-cream">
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
                    <Link
                        href="/"
                        aria-label={`${config.restaurant.name} home`}
                        className="shrink-0">
                        <Logo priority className="h-20 w-auto translate-y-1 sm:h-24 lg:h-[108px] lg:translate-y-3" />
                    </Link>
                    <span
                        aria-hidden="true"
                        className="hidden h-9 w-px bg-foreground/20 sm:block lg:h-11"
                    />
                    <p className="hidden max-w-[190px] font-serif text-[13px] italic leading-[1.15] tracking-tight text-basil sm:block lg:max-w-[230px] lg:text-[15px]">
                        {tagline}
                    </p>
                </div>

                {/* Desktop navigation */}
                <div className="hidden items-center gap-5 lg:flex xl:gap-7">
                    <Link
                        href="/"
                        aria-current={isHome ? 'page' : undefined}
                        className={cn(
                            'inline-flex items-center gap-2 rounded-full px-4 py-2 text-sm font-bold transition-colors sm:px-5',
                            isHome
                                ? 'bg-primary text-primary-foreground shadow-sm'
                                : 'text-foreground hover:bg-primary/10 hover:text-primary'
                        )}>
                        <Home className="h-4 w-4" aria-hidden="true" />
                        Home
                    </Link>

                    {secondaryLinks.map(({ label, href }) => {
                        const isActive = pathname === href;

                        return (
                            <Link
                                key={label}
                                href={href}
                                aria-current={isActive ? 'page' : undefined}
                                className={cn(
                                    'inline-flex items-center gap-1 text-sm font-semibold transition-colors hover:text-primary',
                                    isActive
                                        ? 'rounded-full bg-primary px-5 py-2 font-bold text-primary-foreground shadow-sm hover:text-primary-foreground'
                                        : 'text-foreground'
                                )}>
                                {label}
                            </Link>
                        );
                    })}
                </div>

                {/* Cart and login */}
                <div className="flex shrink-0 items-center gap-3 sm:gap-4">
                    {!config.isAcceptingOrders && (
                        <span className="hidden rounded-full bg-amber-100 px-3 py-1 text-[11px] font-bold text-amber-900 sm:inline-flex">
                            Not accepting orders
                        </span>
                    )}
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

                    {isAuthenticated && user ? (
                        <Link
                            href="/profile"
                            className="flex items-center gap-2 rounded-full text-foreground transition-opacity hover:opacity-80">
                            <span className="flex h-9 w-9 items-center justify-center rounded-full bg-primary font-display text-sm font-semibold leading-none text-primary-foreground">
                                {getInitials(user.fullName)}
                            </span>
                            <span className="hidden max-w-[120px] truncate text-sm font-bold sm:inline">
                                {user.fullName.split(' ')[0]}
                            </span>
                            <ChevronDown
                                className={cn('hidden h-4 w-4 sm:inline', isAccountPage && 'rotate-180')}
                                aria-hidden="true"
                            />
                        </Link>
                    ) : (
                        <Button
                            asChild
                            size="sm"
                            className="h-9 rounded-full bg-primary px-3 text-sm font-bold text-primary-foreground hover:bg-primary/90 sm:h-10 sm:px-5">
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
