'use client';

import React from 'react';
import Link from 'next/link';
import { Phone, ShoppingBasket } from 'lucide-react';

import { Button } from '../ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { useCartCount } from '@/hooks/use-cart-count';
import Logo from './logo';

const Header = () => {
    const cartCount = useCartCount();

    return (
        <header className="border-b border-border bg-white/95 backdrop-blur-sm">
            <nav className="container flex items-center justify-between gap-3 py-3 lg:py-4">
                <div className="flex w-full items-center justify-between gap-3 md:w-auto md:justify-start md:gap-4">
                    <Link href="/" aria-label="Pizzaiolo home" className="shrink-0">
                        <Logo priority />
                    </Link>
                    <Select>
                        <SelectTrigger className="w-[160px] focus:ring-0 sm:w-[180px]">
                            <SelectValue placeholder="Select Restaurant" />
                        </SelectTrigger>
                        <SelectContent>
                            <SelectItem value="cheesy-delight">Cheesy Delight</SelectItem>
                            <SelectItem value="pizza-hut">Pizza Hut</SelectItem>
                            <SelectItem value="kids-corner">Kids corner</SelectItem>
                        </SelectContent>
                    </Select>
                </div>

                {/* Tablet & desktop navigation */}
                <div className="hidden items-center gap-x-5 md:flex lg:gap-x-6">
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

                    <Button asChild size="sm">
                        <Link href="/login">Login</Link>
                    </Button>
                </div>
            </nav>
        </header>
    );
};

export default Header;
