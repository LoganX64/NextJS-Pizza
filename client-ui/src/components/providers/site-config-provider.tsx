'use client';

import {
    createContext,
    useCallback,
    useContext,
    useEffect,
    useMemo,
    useState,
    type ReactNode,
} from 'react';

import { endpoints } from '@/lib/api';
import type { SiteConfig } from '@/lib/api/types';
import { getErrorMessage } from '@/lib/errors';

/** Fallback matching the seeded restaurant so the chrome still renders if the API is down. */
export const DEFAULT_SITE_CONFIG: SiteConfig = {
    restaurant: {
        name: 'Pizzaiolo',
        tagline: 'Crafted with Passion, Baked with Tradition.',
        description:
            'Italian heritage meets modern pizzeria. Wood-fired pizzas crafted with passion and delivered fresh in 45 minutes.',
        phone: '+91 9800 098 998',
        email: 'hello@pizzaiolo.com',
        addressLine1: '12 Slice Street, Sector 21',
        addressLine2: null,
        city: 'New Delhi',
        state: 'New Delhi',
        postalCode: '110001',
        country: 'IN',
        currency: 'INR',
        timezone: 'Asia/Kolkata',
    },
    openingHours: [
        { dayOfWeek: 0, dayLabel: 'Sunday', opensAt: '12:00', closesAt: '22:00', isClosed: false },
        { dayOfWeek: 1, dayLabel: 'Monday', opensAt: '11:00', closesAt: '23:00', isClosed: false },
        { dayOfWeek: 2, dayLabel: 'Tuesday', opensAt: '11:00', closesAt: '23:00', isClosed: false },
        { dayOfWeek: 3, dayLabel: 'Wednesday', opensAt: '11:00', closesAt: '23:00', isClosed: false },
        { dayOfWeek: 4, dayLabel: 'Thursday', opensAt: '11:00', closesAt: '23:00', isClosed: false },
        { dayOfWeek: 5, dayLabel: 'Friday', opensAt: '11:00', closesAt: '00:00', isClosed: false },
        { dayOfWeek: 6, dayLabel: 'Saturday', opensAt: '11:00', closesAt: '00:00', isClosed: false },
    ],
    currency: 'INR',
    deliveryFeePaise: 4900,
    freeDeliveryThresholdPaise: 49900,
    minOrderPaise: 0,
    estimatedDeliveryMinutes: 45,
    isAcceptingOrders: true,
    isOpenNow: true,
    socialLinks: { instagram: '#', facebook: '#', youtube: '#' },
};

interface SiteConfigContextValue {
    config: SiteConfig;
    loading: boolean;
    error: string | null;
    refresh: () => Promise<void>;
}

const SiteConfigContext = createContext<SiteConfigContextValue | null>(null);

export function SiteConfigProvider({ children }: { children: ReactNode }) {
    const [config, setConfig] = useState<SiteConfig>(DEFAULT_SITE_CONFIG);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    const refresh = useCallback(async () => {
        setLoading(true);
        try {
            const next = await endpoints.catalog.getSiteConfig();
            setConfig(next);
            setError(null);
        } catch (err) {
            setError(getErrorMessage(err, 'Unable to load restaurant information.'));
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        void refresh();
    }, [refresh]);

    const value = useMemo<SiteConfigContextValue>(
        () => ({ config, loading, error, refresh }),
        [config, loading, error, refresh]
    );

    return <SiteConfigContext.Provider value={value}>{children}</SiteConfigContext.Provider>;
}

export function useSiteConfig(): SiteConfigContextValue {
    const context = useContext(SiteConfigContext);
    if (!context) {
        throw new Error('useSiteConfig must be used within a SiteConfigProvider');
    }
    return context;
}
