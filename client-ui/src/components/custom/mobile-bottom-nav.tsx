'use client';

import { useState } from 'react';
import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import { Home, LogOut, Phone, ShoppingBasket, User, UtensilsCrossed } from 'lucide-react';

import { Button } from '@/components/ui/button';
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogHeader,
    DialogTitle,
} from '@/components/ui/dialog';
import { useCart } from '@/components/providers/cart-provider';
import { useSession } from '@/components/providers/session-provider';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { cn } from '@/lib/utils';

type ActiveTab = 'home' | 'menu' | 'cart' | 'profile';

/**
 * Fixed mobile-only bottom navigation bar with Home, Menu, Cart, and Profile tabs.
 * Uses z-40 so Radix dialogs (z-50) always layer cleanly above it.
 */
export const MobileBottomNav = () => {
    const pathname = usePathname();
    const router = useRouter();
    const { itemCount: cartCount } = useCart();
    const { user, isAuthenticated, logout } = useSession();
    const { config } = useSiteConfig();
    const [sectionTab, setSectionTab] = useState<'home' | 'menu'>('home');
    const [profileOpen, setProfileOpen] = useState(false);

    const activeTab: ActiveTab = profileOpen
        ? 'profile'
        : pathname === '/cart'
            ? 'cart'
            : pathname === '/'
                ? sectionTab
                : 'home';

    const handleHomeClick = () => {
        setSectionTab('home');
        if (pathname === '/') {
            window.scrollTo({ top: 0, behavior: 'smooth' });
        }
    };

    const handleMenuClick = (event: React.MouseEvent<HTMLAnchorElement>) => {
        setSectionTab('menu');
        if (pathname === '/') {
            event.preventDefault();
            document.getElementById('menu')?.scrollIntoView({ behavior: 'smooth' });
        }
    };

    const handleLogout = async () => {
        setProfileOpen(false);
        await logout();
        router.push('/login');
    };

    const navItemClass = (isActive: boolean) =>
        cn(
            'relative flex flex-col items-center justify-center gap-1 py-1.5 text-[11px] transition-colors',
            isActive ? 'font-bold text-primary' : 'font-medium text-muted-foreground hover:text-foreground'
        );

    const iconPillClass = (isActive: boolean) =>
        cn(
            'relative flex h-7 w-11 items-center justify-center rounded-full transition-colors',
            isActive && 'bg-red-50'
        );

    return (
        <>
            <nav
                aria-label="Mobile bottom navigation"
                className="fixed inset-x-0 bottom-0 z-40 border-t border-stone-200/80 bg-white/95 backdrop-blur supports-[backdrop-filter]:bg-white/85 md:hidden">
                <div className="grid h-16 grid-cols-4 items-center px-2">
                    <Link
                        href="/"
                        onClick={handleHomeClick}
                        aria-current={activeTab === 'home' ? 'page' : undefined}
                        className={navItemClass(activeTab === 'home')}>
                        <span className={iconPillClass(activeTab === 'home')}>
                            <Home className="h-5 w-5" />
                        </span>
                        <span>Home</span>
                    </Link>

                    <Link
                        href="/#menu"
                        onClick={handleMenuClick}
                        aria-current={activeTab === 'menu' ? 'page' : undefined}
                        className={navItemClass(activeTab === 'menu')}>
                        <span className={iconPillClass(activeTab === 'menu')}>
                            <UtensilsCrossed className="h-5 w-5" />
                        </span>
                        <span>Menu</span>
                    </Link>

                    <Link
                        href="/cart"
                        aria-current={activeTab === 'cart' ? 'page' : undefined}
                        aria-label={`Cart (${cartCount} items)`}
                        className={navItemClass(activeTab === 'cart')}>
                        <span className={iconPillClass(activeTab === 'cart')}>
                            <ShoppingBasket className="h-5 w-5" />
                            {cartCount > 0 && (
                                <span className="absolute right-1 top-0 flex h-4 min-w-[16px] items-center justify-center rounded-full bg-primary px-1 text-[10px] font-bold leading-none text-white">
                                    {cartCount}
                                </span>
                            )}
                        </span>
                        <span>Cart</span>
                    </Link>

                    <button
                        type="button"
                        onClick={() => setProfileOpen(true)}
                        aria-expanded={profileOpen}
                        className={navItemClass(activeTab === 'profile')}>
                        <span className={iconPillClass(activeTab === 'profile')}>
                            <User className="h-5 w-5" />
                        </span>
                        <span>Profile</span>
                    </button>
                </div>
            </nav>

            <Dialog open={profileOpen} onOpenChange={setProfileOpen}>
                <DialogContent className="inset-x-0 bottom-0 left-0 top-auto flex w-full max-w-none translate-x-0 translate-y-0 flex-col gap-4 rounded-b-none rounded-t-2xl border-x-0 border-b-0 bg-white p-5 data-[state=closed]:zoom-out-100 data-[state=open]:zoom-in-100 data-[state=closed]:slide-out-to-bottom data-[state=open]:slide-in-from-bottom sm:rounded-b-none sm:rounded-t-2xl">
                    <div
                        aria-hidden="true"
                        className="mx-auto -mt-1 h-1 w-10 rounded-full bg-stone-300"
                    />
                    <DialogHeader className="text-left">
                        <div className="flex items-center gap-3">
                            <div className="flex h-11 w-11 items-center justify-center rounded-full bg-red-50 text-primary">
                                <User className="h-5 w-5" />
                            </div>
                            <div>
                                <DialogTitle className="text-lg font-bold">
                                    {isAuthenticated && user ? user.fullName : 'Account'}
                                </DialogTitle>
                                <DialogDescription className="text-xs">
                                    {isAuthenticated && user ? user.email : 'Quick links & support'}
                                </DialogDescription>
                            </div>
                        </div>
                    </DialogHeader>

                    <div className="space-y-2 border-t border-stone-100 pt-3 text-sm">
                        <Link
                            href="/orders"
                            onClick={() => setProfileOpen(false)}
                            className="flex items-center justify-between rounded-lg px-3 py-2.5 font-medium transition-colors hover:bg-red-50/70">
                            <span>My Orders</span>
                        </Link>
                        <Link
                            href="/cart"
                            onClick={() => setProfileOpen(false)}
                            className="flex items-center justify-between rounded-lg px-3 py-2.5 font-medium transition-colors hover:bg-red-50/70">
                            <span>My Cart</span>
                            <span className="rounded-full bg-red-50 px-2 py-0.5 text-xs font-bold text-primary">
                                {cartCount} {cartCount === 1 ? 'item' : 'items'}
                            </span>
                        </Link>
                        {isAuthenticated && (
                            <Link
                                href="/profile"
                                onClick={() => setProfileOpen(false)}
                                className="flex items-center justify-between rounded-lg px-3 py-2.5 font-medium transition-colors hover:bg-red-50/70">
                                <span>My Profile</span>
                            </Link>
                        )}
                        <Link
                            href="/#menu"
                            onClick={() => setProfileOpen(false)}
                            className="flex items-center justify-between rounded-lg px-3 py-2.5 font-medium transition-colors hover:bg-red-50/70">
                            <span>Browse Full Menu</span>
                        </Link>
                        <div className="flex items-center gap-2 px-3 py-2 text-muted-foreground">
                            <Phone className="h-4 w-4 text-primary" />
                            <span>{config.restaurant.phone}</span>
                        </div>
                    </div>

                    {isAuthenticated ? (
                        <Button
                            type="button"
                            variant="outline"
                            onClick={handleLogout}
                            className="w-full justify-center gap-2 rounded-full">
                            <LogOut className="h-4 w-4" />
                            <span>Logout</span>
                        </Button>
                    ) : (
                        <Button
                            asChild
                            variant="outline"
                            className="w-full justify-center gap-2 rounded-full">
                            <Link href="/login" onClick={() => setProfileOpen(false)}>
                                <LogOut className="h-4 w-4" />
                                <span>Login</span>
                            </Link>
                        </Button>
                    )}
                </DialogContent>
            </Dialog>
        </>
    );
};
