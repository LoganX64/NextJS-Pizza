'use client';

import { usePathname } from 'next/navigation';

import AccountFooter from '@/components/account/account-footer';
import Footer from './footer';

const accountRoutes = ['/orders', '/profile'];

/** Renders the slim account footer on account pages and the main footer elsewhere. */
export const ConditionalFooter = () => {
    const pathname = usePathname();

    if (accountRoutes.includes(pathname)) {
        return <AccountFooter />;
    }

    return <Footer />;
};
