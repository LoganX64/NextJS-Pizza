'use client';

import { useState } from 'react';
import Link from 'next/link';
import { Eye, EyeOff, LogIn } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import Logo from '@/components/custom/logo';

const INPUT_CLASS =
    'w-full rounded-lg border border-input bg-white px-3.5 py-2.5 text-sm text-foreground ring-offset-background placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2';

export const LoginForm = () => {
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [showPassword, setShowPassword] = useState(false);
    const [error, setError] = useState('');
    const [signedIn, setSignedIn] = useState(false);

    const handleSubmit = (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!email.trim() || !password.trim()) {
            setError('Please enter both your email and password.');
            return;
        }

        setError('');
        setSignedIn(true);
    };

    return (
        <Card className="mx-auto w-full max-w-md rounded-2xl border border-border bg-white p-6 shadow-sm sm:p-8">
            <div className="flex flex-col items-center text-center">
                <Logo className="h-16 w-auto" priority />
                <h1 className="mt-4 text-2xl font-black tracking-tight text-foreground sm:text-3xl">
                    Welcome back
                </h1>
                <p className="mt-1 text-sm text-muted-foreground">
                    Sign in to your Pizzaiolo account
                </p>
            </div>

            {signedIn ? (
                <div className="mt-6 space-y-4 rounded-xl border border-border bg-cream/65 p-5 text-center">
                    <p className="text-sm font-semibold text-foreground">
                        Signed in as <span className="text-primary">{email.trim()}</span>
                    </p>
                    <p className="text-xs text-muted-foreground">
                        Account authentication is currently in preview mode.
                    </p>
                    <Button asChild className="w-full rounded-full font-bold">
                        <Link href="/#menu">Browse the menu</Link>
                    </Button>
                </div>
            ) : (
                <form onSubmit={handleSubmit} className="mt-6 space-y-4" noValidate>
                    <div className="space-y-1.5">
                        <Label htmlFor="login-email">Email address</Label>
                        <input
                            id="login-email"
                            type="email"
                            autoComplete="email"
                            value={email}
                            onChange={(e) => setEmail(e.target.value)}
                            placeholder="you@example.com"
                            className={INPUT_CLASS}
                            required
                        />
                    </div>

                    <div className="space-y-1.5">
                        <Label htmlFor="login-password">Password</Label>
                        <div className="relative">
                            <input
                                id="login-password"
                                type={showPassword ? 'text' : 'password'}
                                autoComplete="current-password"
                                value={password}
                                onChange={(e) => setPassword(e.target.value)}
                                placeholder="Enter your password"
                                className={`${INPUT_CLASS} pr-10`}
                                required
                            />
                            <button
                                type="button"
                                onClick={() => setShowPassword((prev) => !prev)}
                                aria-label={showPassword ? 'Hide password' : 'Show password'}
                                className="absolute right-3 top-1/2 -translate-y-1/2 text-muted-foreground transition-colors hover:text-foreground"
                            >
                                {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                            </button>
                        </div>
                    </div>

                    {error && <p className="text-xs font-medium text-destructive">{error}</p>}

                    <Button type="submit" size="lg" className="w-full rounded-full font-bold">
                        <LogIn className="h-4 w-4" />
                        <span>Sign in</span>
                    </Button>
                </form>
            )}

            <p className="mt-6 text-center text-xs text-muted-foreground">
                Just browsing?{' '}
                <Link href="/#menu" className="font-semibold text-primary hover:underline">
                    Return to menu
                </Link>
            </p>
        </Card>
    );
};
