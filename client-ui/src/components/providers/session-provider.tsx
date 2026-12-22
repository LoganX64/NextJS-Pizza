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
import { api } from '@/lib/api/client';
import type { LoginRequest, RegisterRequest, RegisterResponse, User } from '@/lib/api/types';

type SessionStatus = 'loading' | 'authenticated' | 'unauthenticated';

interface SessionContextValue {
    user: User | null;
    status: SessionStatus;
    isAuthenticated: boolean;
    login: (body: LoginRequest) => Promise<User>;
    register: (body: RegisterRequest) => Promise<RegisterResponse['data']>;
    verifyEmail: (email: string, code: string) => Promise<User>;
    logout: () => Promise<void>;
    clearSession: () => void;
    refreshUser: () => Promise<User | null>;
    setUser: (user: User) => void;
}

const SessionContext = createContext<SessionContextValue | null>(null);

const SESSION_HINT_KEY = 'pizzaiolo.hasSession';

function hasSessionHint(): boolean {
    if (typeof window === 'undefined') return false;
    try {
        return window.localStorage.getItem(SESSION_HINT_KEY) === '1';
    } catch {
        // If storage is unavailable, fall back to the cookie-based probe.
        return true;
    }
}

function setSessionHint(active: boolean): void {
    if (typeof window === 'undefined') return;
    try {
        if (active) {
            window.localStorage.setItem(SESSION_HINT_KEY, '1');
        } else {
            window.localStorage.removeItem(SESSION_HINT_KEY);
        }
    } catch {
        // Storage may be unavailable (private mode); session still works in memory.
    }
}

export function SessionProvider({ children }: { children: ReactNode }) {
    const [user, setUserState] = useState<User | null>(null);
    const [status, setStatus] = useState<SessionStatus>('loading');

    useEffect(() => {
        let cancelled = false;

        const restore = async () => {
            if (!hasSessionHint()) {
                if (!cancelled) {
                    setUserState(null);
                    setStatus('unauthenticated');
                }
                return;
            }

            const session = await api.refreshSession();
            if (cancelled) return;

            if (!session) {
                setSessionHint(false);
                setUserState(null);
                setStatus('unauthenticated');
                return;
            }

            setSessionHint(true);
            setUserState(session.user);
            setStatus('authenticated');

            try {
                const fresh = await endpoints.auth.me();
                if (!cancelled) setUserState(fresh);
            } catch {
                // Keep the session user returned by refresh if /me is unreachable.
            }
        };

        void restore();

        return () => {
            cancelled = true;
        };
    }, []);

    const setUser = useCallback((next: User) => {
        setUserState(next);
        setStatus('authenticated');
    }, []);

    const login = useCallback(async (body: LoginRequest) => {
        const session = await endpoints.auth.login(body);
        setSessionHint(true);
        setUserState(session.user);
        setStatus('authenticated');
        return session.user;
    }, []);

    const register = useCallback(async (body: RegisterRequest) => {
        return endpoints.auth.register(body);
    }, []);

    const verifyEmail = useCallback(async (email: string, code: string) => {
        const session = await endpoints.auth.verifyEmail({ email, code });
        setSessionHint(true);
        setUserState(session.user);
        setStatus('authenticated');
        return session.user;
    }, []);

    const clearSession = useCallback(() => {
        setSessionHint(false);
        setUserState(null);
        setStatus('unauthenticated');
    }, []);

    const logout = useCallback(async () => {
        try {
            await endpoints.auth.logout();
        } catch {
            // Clearing local state is enough even if the network call fails.
        } finally {
            setSessionHint(false);
            setUserState(null);
            setStatus('unauthenticated');
        }
    }, []);

    const refreshUser = useCallback(async () => {
        try {
            const fresh = await endpoints.users.me();
            setUserState(fresh);
            setStatus('authenticated');
            return fresh;
        } catch {
            return null;
        }
    }, []);

    const value = useMemo<SessionContextValue>(
        () => ({
            user,
            status,
            isAuthenticated: status === 'authenticated',
            login,
            register,
            verifyEmail,
            logout,
            clearSession,
            refreshUser,
            setUser,
        }),
        [user, status, login, register, verifyEmail, logout, clearSession, refreshUser, setUser]
    );

    return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): SessionContextValue {
    const context = useContext(SessionContext);
    if (!context) {
        throw new Error('useSession must be used within a SessionProvider');
    }
    return context;
}
