'use client';

import { usePathname } from 'next/navigation';

/**
 * Keeps the regular site chrome (footer, mobile bottom navigation) out of the
 * immersive login experience without duplicating the root layout.
 */
export const HideOnLogin = ({ children }: { children: React.ReactNode }) => {
    const pathname = usePathname();

    if (pathname === '/login') {
        return null;
    }

    return <>{children}</>;
};
