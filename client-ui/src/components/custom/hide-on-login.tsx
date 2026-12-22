'use client';

import { usePathname } from 'next/navigation';

/**
 * Keeps the regular site chrome (footer, mobile bottom navigation) out of the
 * immersive login experience without duplicating the root layout.
 */
export const HideOnLogin = ({ children }: { children: React.ReactNode }) => {
    const pathname = usePathname();

    const isImmersive = pathname === '/login' || pathname === '/reset-password';
    if (isImmersive) {
        return null;
    }

    return <>{children}</>;
};
