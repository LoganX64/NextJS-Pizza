'use client';

import { useEffect } from 'react';
import { usePathname, useRouter } from 'next/navigation';

import { useSession } from '@/components/providers/session-provider';

/** Redirects unauthenticated visitors to /login and renders children once signed in. */
export function AuthGuard({ children }: { children: React.ReactNode }) {
    const { status } = useSession();
    const router = useRouter();
    const pathname = usePathname();

    useEffect(() => {
        if (status !== 'unauthenticated') return;
        const next = pathname && pathname !== '/login' ? `?next=${encodeURIComponent(pathname)}` : '';
        router.replace(`/login${next}`);
    }, [status, router, pathname]);

    if (status !== 'authenticated') {
        return (
            <div className="container py-24 text-center text-sm text-muted-foreground">
                {status === 'loading' ? 'Checking your session…' : 'Redirecting to login…'}
            </div>
        );
    }

    return <>{children}</>;
}
