'use client';

import React, { useEffect, useState } from 'react';
import Link from 'next/link';
import { Menu, Phone, ShoppingBasket, X } from 'lucide-react';

import { Button } from '../ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { CART_UPDATED_EVENT, getCartCount } from '@/lib/cart';
import Logo from './logo';

const Header = () => {
    const [cartCount, setCartCount] = useState(0);
    const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

    useEffect(() => {
        const syncCartCount = () => setCartCount(getCartCount());

        syncCartCount();
        window.addEventListener(CART_UPDATED_EVENT, syncCartCount);
        window.addEventListener('storage', syncCartCount);

        return () => {
            window.removeEventListener(CART_UPDATED_EVENT, syncCartCount);
            window.removeEventListener('storage', syncCartCount);
        };
    }, []);

    return (
        <header className="border-b border-stone-100 bg-white">
            <nav className="container flex items-center justify-between gap-4 py-4 lg:py-5">
                <div className="flex items-center gap-3 sm:gap-4">
                    <Link href="/" aria-label="Pizza home">
                        <Logo />
                    </Link>
                    <div className="hidden sm:block">
                        <Select>
                            <SelectTrigger className="w-[165px] focus:ring-0 lg:w-[180px]">
                                <SelectValue placeholder="Select Restaurant" />
                            </SelectTrigger>
                            <SelectContent>
                                <SelectItem value="cheesy-delight">Cheesy Delight</SelectItem>
                                <SelectItem value="pizza-hut">Pizza Hut</SelectItem>
                                <SelectItem value="kids-corner">Kids corner</SelectItem>
                            </SelectContent>
                        </Select>
                    </div>
                </div>

                {/* Desktop navigation */}
                <div className="hidden items-center gap-x-6 lg:flex">
                    <ul className="flex items-center space-x-5 font-medium">
                        <li>
                            <Link className="transition-colors hover:text-primary" href="/#menu">
                                Menu
                            </Link>
                        </li>
                        <li>
                            <Link className="transition-colors hover:text-primary" href="/">
                                Orders
                            </Link>
                        </li>
                    </ul>

                    <Link
                        href="/cart"
                        aria-label={`Cart (${cartCount} items)`}
                        className="relative inline-flex items-center p-1 transition-colors hover:text-primary">
                        <ShoppingBasket className="h-5 w-5" />
                        {cartCount > 0 && (
                            <span className="absolute -right-2 -top-2 flex h-5 min-w-[20px] items-center justify-center rounded-full bg-primary px-1 text-[11px] font-bold text-white">
                                {cartCount}
                            </span>
                        )}
                    </Link>

                    <div className="hidden items-center gap-1.5 text-sm font-medium xl:flex">
                        <Phone className="h-4 w-4 text-primary" />
                        <span>+91 9800 098 998</span>
                    </div>

                    <Button size="sm">Logout</Button>
                </div>

                {/* Mobile & tablet actions */}
                <div className="flex items-center gap-3 lg:hidden">
                    <Link
                        href="/cart"
                        aria-label={`Cart (${cartCount} items)`}
                        className="relative inline-flex items-center p-1.5 transition-colors hover:text-primary">
                        <ShoppingBasket className="h-5 w-5" />
                        {cartCount > 0 && (
                            <span className="absolute -right-1.5 -top-1.5 flex h-5 min-w-[20px] items-center justify-center rounded-full bg-primary px-1 text-[11px] font-bold text-white">
                                {cartCount}
                            </span>
                        )}
                    </Link>

                    <Button
                        type="button"
                        variant="ghost"
                        size="icon"
                        onClick={() => setMobileMenuOpen((prev) => !prev)}
                        aria-expanded={mobileMenuOpen}
                        aria-label={mobileMenuOpen ? 'Close navigation menu' : 'Open navigation menu'}>
                        {mobileMenuOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
                    </Button>
                </div>
            </nav>

            {/* Collapsible mobile & tablet drawer */}
            {mobileMenuOpen && (
                <div className="border-t border-stone-100 bg-white lg:hidden">
                    <div className="container flex flex-col gap-4 py-4">
                        <div className="sm:hidden">
                            <Select>
                                <SelectTrigger className="w-full focus:ring-0">
                                    <SelectValue placeholder="Select Restaurant" />
                                </SelectTrigger>
                                <SelectContent>
                                    <SelectItem value="cheesy-delight">Cheesy Delight</SelectItem>
                                    <SelectItem value="pizza-hut">Pizza Hut</SelectItem>
                                    <SelectItem value="kids-corner">Kids corner</SelectItem>
                                </SelectContent>
                            </Select>
                        </div>

                        <ul className="flex flex-col gap-1 font-medium">
                            <li>
                                <Link
                                    href="/#menu"
                                    onClick={() => setMobileMenuOpen(false)}
                                    className="block rounded-md px-2 py-2 transition-colors hover:bg-orange-50 hover:text-primary">
                                    Menu
                                </Link>
                            </li>
                            <li>
                                <Link
                                    href="/"
                                    onClick={() => setMobileMenuOpen(false)}
                                    className="block rounded-md px-2 py-2 transition-colors hover:bg-orange-50 hover:text-primary">
                                    Orders
                                </Link>
                            </li>
                        </ul>

                        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-stone-100 pt-3">
                            <div className="flex items-center gap-1.5 text-sm font-medium text-muted-foreground">
                                <Phone className="h-4 w-4 text-primary" />
                                <span>+91 9800 098 998</span>
                            </div>
                            <Button size="sm">Logout</Button>
                        </div>
                    </div>
                </div>
            )}
        </header>
    );
};

export default Header;
