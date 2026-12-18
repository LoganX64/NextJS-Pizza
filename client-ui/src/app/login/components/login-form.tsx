'use client';

import { useState } from 'react';
import Image from 'next/image';
import Link from 'next/link';
import { CheckCircle2, Eye, EyeOff, Lock, LogIn, Mail } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';

const INPUT_CLASS =
    'h-[52px] w-full rounded-2xl border border-[#dccdaa] bg-[#fbf5e6] pl-12 pr-12 text-[15px] text-[#3b2b1c] shadow-[inset_0_1px_2px_rgba(120,90,40,0.08)] outline-none transition-colors placeholder:text-[#9c8c72] focus:border-[#b11a12]/60 focus:ring-2 focus:ring-[#b11a12]/20 sm:h-14';

const AppleLogo = ({ className }: { className?: string }) => (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className={className}>
        <path d="M16.365 1.43c0 1.14-.42 2.2-1.26 3.05-.9.94-2.02 1.48-3.16 1.39a3.6 3.6 0 0 1-.03-.46c0-1.13.48-2.3 1.28-3.1.83-.83 2.05-1.43 3.13-1.48.02.2.04.4.04.6ZM20.9 17.1c-.55 1.27-.82 1.84-1.54 2.97-.99 1.56-2.38 3.5-4.1 3.52-1.53.02-1.92-.99-4-.98-2.07.01-2.5 1-4.03.98-1.72-.02-3.04-1.77-4.03-3.33C.14 15.94-.2 10.61 1.7 7.72c1.34-2.06 3.46-3.27 5.45-3.27 2.03 0 3.3 1.11 4.98 1.11 1.63 0 2.62-1.11 4.97-1.11 1.77 0 3.64.96 4.98 2.63-4.38 2.4-3.67 8.66-1.18 10.02Z" />
    </svg>
);

const socialProviders = [
    { label: 'Google', src: '/icons/google.png', width: 64, height: 64 },
    { label: 'Facebook', src: '/icons/facebook.png', width: 64, height: 64 },
];

export const LoginForm = () => {
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [showPassword, setShowPassword] = useState(false);
    const [remember, setRemember] = useState(true);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const [signedIn, setSignedIn] = useState(false);

    const handleSubmit = (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!email.trim() || !password.trim()) {
            setError('Please enter both your email and password.');
            return;
        }

        if (!email.includes('@')) {
            setError('Please enter a valid email address.');
            return;
        }

        setError('');
        setNotice('');
        setSignedIn(true);
    };

    const showNotice = (message: string) => {
        setError('');
        setNotice(message);
    };

    return (
        <div className="relative w-full max-w-[520px] lg:mt-10 lg:ml-auto lg:max-w-[460px]">
            <Image
                src="/icons/brand/basil-leaf-cutout.png"
                alt=""
                width={338}
                height={205}
                aria-hidden="true"
                className="pointer-events-none absolute -left-5 -top-7 z-20 w-24 -rotate-[24deg] drop-shadow-[0_12px_18px_rgba(0,0,0,0.4)] sm:-left-6 sm:-top-9 sm:w-28"
            />
            <Image
                src="/icons/brand/basil-leaf-cutout.png"
                alt=""
                width={338}
                height={205}
                aria-hidden="true"
                className="pointer-events-none absolute -bottom-8 -right-5 z-20 w-24 rotate-[150deg] drop-shadow-[0_12px_18px_rgba(0,0,0,0.4)] sm:-bottom-10 sm:-right-7 sm:w-28"
            />

            <div className="relative overflow-hidden rounded-[26px] border border-[#e6d6b3] bg-[#f8f0dc] p-6 shadow-[0_40px_100px_-30px_rgba(15,5,0,0.75)] sm:p-8 lg:p-8">
                <Image
                    src="/icons/brand/colosseum-cutout.png"
                    alt=""
                    width={1519}
                    height={986}
                    aria-hidden="true"
                    className="pointer-events-none absolute -right-14 top-4 w-[360px] max-w-none opacity-[0.16] sm:-right-16 sm:top-2 sm:w-[420px] lg:w-[380px]"
                />

                <div className="relative z-10">
                    <div className="flex flex-col items-center text-center">
                        <Image
                            src="/icons/illustrations/italy-flag.png"
                            alt=""
                            width={229}
                            height={116}
                            aria-hidden="true"
                            className="h-6 w-auto opacity-90"
                        />
                        <h2 className="mt-3 font-display text-[2.5rem] font-semibold leading-none tracking-tight text-[#174a28] sm:text-[2.75rem] lg:text-[2.6rem]">
                            Login
                        </h2>
                        <p className="mt-2.5 text-[15px] text-[#3d2b1c] sm:text-base">Sign in to your account</p>
                    </div>

                    {signedIn ? (
                        <div className="mt-6 rounded-2xl border border-[#dccdaa] bg-[#fbf5e6] p-6 text-center">
                            <CheckCircle2 className="mx-auto h-9 w-9 text-[#2f7d4f]" aria-hidden="true" />
                            <p className="mt-3 text-sm font-semibold text-[#3b2b1c]">
                                Signed in as <span className="text-[#a5140d]">{email.trim()}</span>
                            </p>
                            <p className="mt-1 text-xs text-[#8a7a62]">
                                Account authentication is currently in preview mode.
                            </p>
                            <Button
                                asChild
                                className="mt-5 h-11 w-full rounded-full bg-[#a5140d] px-6 font-bold text-white hover:bg-[#8d100a]">
                                <Link href="/#menu">Browse the menu</Link>
                            </Button>
                            <button
                                type="button"
                                onClick={() => setSignedIn(false)}
                                className="mt-3 text-xs font-semibold text-[#8a7a62] underline underline-offset-2 transition-colors hover:text-[#3b2b1c]">
                                Sign out
                            </button>
                        </div>
                    ) : (
                        <form onSubmit={handleSubmit} className="mt-6 space-y-4" noValidate>
                            <div>
                                <Label htmlFor="login-email" className="sr-only">
                                    Email address
                                </Label>
                                <div className="relative">
                                    <Mail
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="login-email"
                                        type="email"
                                        autoComplete="email"
                                        value={email}
                                        onChange={(event) => setEmail(event.target.value)}
                                        placeholder="Email address"
                                        className={INPUT_CLASS}
                                        required
                                    />
                                </div>
                            </div>

                            <div>
                                <Label htmlFor="login-password" className="sr-only">
                                    Password
                                </Label>
                                <div className="relative">
                                    <Lock
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="login-password"
                                        type={showPassword ? 'text' : 'password'}
                                        autoComplete="current-password"
                                        value={password}
                                        onChange={(event) => setPassword(event.target.value)}
                                        placeholder="Password"
                                        className={INPUT_CLASS}
                                        required
                                    />
                                    <button
                                        type="button"
                                        onClick={() => setShowPassword((prev) => !prev)}
                                        aria-label={showPassword ? 'Hide password' : 'Show password'}
                                        className="absolute right-4 top-1/2 -translate-y-1/2 text-[#8a7355] transition-colors hover:text-[#3b2b1c]">
                                        {showPassword ? (
                                            <Eye className="h-5 w-5" aria-hidden="true" />
                                        ) : (
                                            <EyeOff className="h-5 w-5" aria-hidden="true" />
                                        )}
                                    </button>
                                </div>
                            </div>

                            <div className="flex items-center justify-between gap-3 pt-1">
                                <label
                                    htmlFor="login-remember"
                                    className="flex cursor-pointer items-center gap-2.5 text-sm font-semibold text-[#3b2b1c]">
                                    <input
                                        id="login-remember"
                                        type="checkbox"
                                        checked={remember}
                                        onChange={(event) => setRemember(event.target.checked)}
                                        className="h-5 w-5 cursor-pointer rounded-[5px] accent-[#b11a12]"
                                    />
                                    Remember me
                                </label>
                                <button
                                    type="button"
                                    onClick={() =>
                                        showNotice(
                                            'Password reset is coming soon. Email hello@pizzaiolo.com and we will help you out.'
                                        )
                                    }
                                    className="text-sm font-bold text-[#a5140d] underline decoration-1 underline-offset-4 transition-colors hover:text-[#7d0d08]">
                                    Forgot password?
                                </button>
                            </div>

                            {error && (
                                <p role="alert" className="text-xs font-semibold text-[#a5140d]">
                                    {error}
                                </p>
                            )}

                            {notice && (
                                <p role="status" className="rounded-xl bg-[#efe4c8] px-3 py-2 text-xs font-medium text-[#6b5638]">
                                    {notice}
                                </p>
                            )}

                            <Button
                                type="submit"
                                className="mt-1 h-14 w-full rounded-full bg-[#a5140d] text-base font-bold text-white shadow-[0_16px_36px_-14px_rgba(120,10,5,0.9)] hover:bg-[#8d100a] sm:text-lg [&_svg]:size-5">
                                <LogIn className="h-5 w-5" aria-hidden="true" />
                                Log In
                            </Button>

                            <div className="flex items-center gap-4 pt-1 text-sm text-[#8a7a62]">
                                <span className="h-px flex-1 bg-[#d9c9a7]" />
                                Or continue with
                                <span className="h-px flex-1 bg-[#d9c9a7]" />
                            </div>

                            <div className="flex items-center justify-center gap-4 sm:gap-6">
                                <button
                                    type="button"
                                    onClick={() => showNotice('Google sign-in is coming soon.')}
                                    aria-label="Continue with Google"
                                    className="flex h-12 w-12 items-center justify-center rounded-full bg-white shadow-[0_8px_20px_-10px_rgba(60,30,0,0.6)] transition-transform hover:-translate-y-0.5 sm:h-14 sm:w-14">
                                    <Image
                                        src={socialProviders[0].src}
                                        alt=""
                                        width={socialProviders[0].width}
                                        height={socialProviders[0].height}
                                        aria-hidden="true"
                                        className="h-8 w-8"
                                    />
                                </button>
                                <button
                                    type="button"
                                    onClick={() => showNotice('Apple sign-in is coming soon.')}
                                    aria-label="Continue with Apple"
                                    className="flex h-12 w-12 items-center justify-center rounded-full bg-white text-black shadow-[0_8px_20px_-10px_rgba(60,30,0,0.6)] transition-transform hover:-translate-y-0.5 sm:h-14 sm:w-14">
                                    <AppleLogo className="h-6 w-6" />
                                </button>
                                <button
                                    type="button"
                                    onClick={() => showNotice('Facebook sign-in is coming soon.')}
                                    aria-label="Continue with Facebook"
                                    className="flex h-12 w-12 items-center justify-center rounded-full bg-white shadow-[0_8px_20px_-10px_rgba(60,30,0,0.6)] transition-transform hover:-translate-y-0.5 sm:h-14 sm:w-14">
                                    <Image
                                        src={socialProviders[1].src}
                                        alt=""
                                        width={socialProviders[1].width}
                                        height={socialProviders[1].height}
                                        aria-hidden="true"
                                        className="h-8 w-8"
                                    />
                                </button>
                            </div>

                            <p className="pt-1 text-center text-sm text-[#4a3726]">
                                Don&apos;t have an account?{' '}
                                <button
                                    type="button"
                                    onClick={() => showNotice('Account creation is coming soon. Please check back shortly.')}
                                    className="font-bold text-[#a5140d] underline decoration-1 underline-offset-4 transition-colors hover:text-[#7d0d08]">
                                    Sign Up
                                </button>
                            </p>
                        </form>
                    )}
                </div>
            </div>
        </div>
    );
};

export default LoginForm;
