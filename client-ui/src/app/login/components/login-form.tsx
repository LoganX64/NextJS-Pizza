'use client';

import { useEffect, useMemo, useState } from 'react';
import Image from 'next/image';
import { useRouter, useSearchParams } from 'next/navigation';
import {
    ArrowLeft,
    Eye,
    EyeOff,
    KeyRound,
    Lock,
    LogIn,
    Mail,
    Phone,
    ShieldCheck,
    UserRound,
} from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { useSession } from '@/components/providers/session-provider';
import { endpoints } from '@/lib/api';
import type { Gender } from '@/lib/api/types';
import { getErrorMessage, getFieldErrors, isApiErrorCode } from '@/lib/errors';
import { cn } from '@/lib/utils';

const INPUT_CLASS =
    'h-[52px] w-full rounded-2xl border border-[#dccdaa] bg-[#fbf5e6] pl-12 pr-12 text-[15px] text-[#3b2b1c] shadow-[inset_0_1px_2px_rgba(120,90,40,0.08)] outline-none transition-colors placeholder:text-[#9c8c72] focus:border-[#b11a12]/60 focus:ring-2 focus:ring-[#b11a12]/20 sm:h-14';

const INPUT_NO_RIGHT_ICON_CLASS = INPUT_CLASS.replace('pr-12', 'pr-4');

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const PASSWORD_ISSUE = 'Password must be 8 to 200 characters and include a letter and a number.';

const AppleLogo = ({ className }: { className?: string }) => (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className={className}>
        <path d="M16.365 1.43c0 1.14-.42 2.2-1.26 3.05-.9.94-2.02 1.48-3.16 1.39a3.6 3.6 0 0 1-.03-.46c0-1.13.48-2.3 1.28-3.1.83-.83 2.05-1.43 3.13-1.48.02.2.04.4.04.6ZM20.9 17.1c-.55 1.27-.82 1.84-1.54 2.97-.99 1.56-2.38 3.5-4.1 3.52-1.53.02-1.92-.99-4-.98-2.07.01-2.5 1-4.03.98-1.72-.02-3.04-1.77-4.03-3.33C.14 15.94-.2 10.61 1.7 7.72c1.34-2.06 3.46-3.27 5.45-3.27 2.03 0 3.3 1.11 4.98 1.11 1.63 0 2.62-1.11 4.97-1.11 1.77 0 3.64.96 4.98 2.63-4.38 2.4-3.67 8.66-1.18 10.02Z" />
    </svg>
);

const socialProviders = [
    { label: 'Google', src: '/icons/google.png', width: 64, height: 64 },
    { label: 'Facebook', src: '/icons/facebook.png', width: 64, height: 64 },
];

type Mode = 'login' | 'register' | 'verify' | 'forgot';

function isValidPassword(password: string): boolean {
    return (
        password.length >= 8 &&
        password.length <= 200 &&
        /[A-Za-z]/.test(password) &&
        /\d/.test(password)
    );
}

function sanitizeNext(raw: string | null): string {
    if (!raw) return '/';
    if (!raw.startsWith('/') || raw.startsWith('//')) return '/';
    if (raw === '/login' || raw.startsWith('/login?') || raw === '/reset-password') return '/';
    return raw;
}

const MODE_COPY: Record<Mode, { title: string; subtitle: string }> = {
    login: { title: 'Login', subtitle: 'Sign in to your account' },
    register: { title: 'Sign Up', subtitle: 'Create your Pizzaiolo account' },
    verify: { title: 'Verify Email', subtitle: 'Enter the 6-digit code we emailed you' },
    forgot: { title: 'Reset Password', subtitle: 'We will email you a secure reset link' },
};

export const LoginForm = () => {
    const router = useRouter();
    const searchParams = useSearchParams();
    const nextParam = searchParams.get('next');
    const safeNext = useMemo(() => sanitizeNext(nextParam), [nextParam]);
    const { status, login, register, verifyEmail } = useSession();

    const [mode, setMode] = useState<Mode>('login');
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [fullName, setFullName] = useState('');
    const [phone, setPhone] = useState('');
    const [gender, setGender] = useState<Gender | ''>('');
    const [code, setCode] = useState('');
    const [showPassword, setShowPassword] = useState(false);
    const [remember, setRemember] = useState(true);
    const [submitting, setSubmitting] = useState(false);
    const [resending, setResending] = useState(false);
    const [cooldown, setCooldown] = useState(0);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

    useEffect(() => {
        if (cooldown <= 0) return;
        const timer = window.setTimeout(() => setCooldown((value) => Math.max(0, value - 1)), 1000);
        return () => window.clearTimeout(timer);
    }, [cooldown]);

    useEffect(() => {
        if (status === 'authenticated') {
            router.replace(safeNext);
        }
    }, [status, router, safeNext]);

    const switchMode = (next: Mode, message = '') => {
        setMode(next);
        setError('');
        setNotice(message);
        setFieldErrors({});
        setPassword('');
        setConfirmPassword('');
        setCode('');
    };

    const showNotice = (message: string) => {
        setError('');
        setNotice(message);
    };

    const handleLogin = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const trimmedEmail = email.trim();
        const nextErrors: Record<string, string> = {};
        if (!trimmedEmail) nextErrors.email = 'Email is required.';
        else if (!EMAIL_PATTERN.test(trimmedEmail)) nextErrors.email = 'Enter a valid email address.';
        if (!password) nextErrors.password = 'Password is required.';
        setFieldErrors(nextErrors);
        if (Object.keys(nextErrors).length > 0) return;

        setError('');
        setNotice('');
        setSubmitting(true);
        try {
            await login({ email: trimmedEmail, password, rememberMe: remember });
            router.replace(safeNext);
        } catch (err) {
            if (isApiErrorCode(err, 'EMAIL_NOT_VERIFIED')) {
                setMode('verify');
                setCooldown(60);
                setNotice(`We sent a 6-digit verification code to ${trimmedEmail}.`);
            } else {
                const mapped = getFieldErrors(err);
                if (Object.keys(mapped).length > 0) setFieldErrors(mapped);
                setError(getErrorMessage(err, 'Unable to sign in. Please try again.'));
            }
        } finally {
            setSubmitting(false);
        }
    };

    const handleRegister = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const trimmedEmail = email.trim();
        const trimmedName = fullName.trim();
        const nextErrors: Record<string, string> = {};
        if (trimmedName.length < 2 || trimmedName.length > 120) {
            nextErrors.fullName = 'Full name must be between 2 and 120 characters.';
        }
        if (!trimmedEmail) nextErrors.email = 'Email is required.';
        else if (!EMAIL_PATTERN.test(trimmedEmail)) nextErrors.email = 'Enter a valid email address.';
        if (!isValidPassword(password)) nextErrors.password = PASSWORD_ISSUE;
        if (confirmPassword !== password) nextErrors.confirmPassword = 'Passwords do not match.';
        setFieldErrors(nextErrors);
        if (Object.keys(nextErrors).length > 0) return;

        setError('');
        setNotice('');
        setSubmitting(true);
        try {
            const result = await register({
                fullName: trimmedName,
                email: trimmedEmail,
                password,
                ...(phone.trim() ? { phone: phone.trim() } : {}),
                ...(gender ? { gender } : {}),
            });
            setMode('verify');
            setCooldown(result.resendAvailableInSeconds ?? 60);
            setPassword('');
            setConfirmPassword('');
            setNotice(
                `We sent a 6-digit verification code to ${result.user.email}. Enter it below to activate your account.`
            );
        } catch (err) {
            const mapped = getFieldErrors(err);
            if (Object.keys(mapped).length > 0) setFieldErrors(mapped);
            setError(getErrorMessage(err, 'Unable to create your account. Please try again.'));
        } finally {
            setSubmitting(false);
        }
    };

    const handleVerify = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const trimmedCode = code.trim();
        if (!/^\d{6}$/.test(trimmedCode)) {
            setFieldErrors({ code: 'Enter the 6-digit verification code.' });
            return;
        }
        setFieldErrors({});
        setError('');
        setSubmitting(true);
        try {
            await verifyEmail(email.trim(), trimmedCode);
            router.replace(safeNext);
        } catch (err) {
            const mapped = getFieldErrors(err);
            if (Object.keys(mapped).length > 0) setFieldErrors(mapped);
            setError(
                isApiErrorCode(err, 'INVALID_CODE')
                    ? 'That code is invalid or has expired. Check the code or request a new one.'
                    : getErrorMessage(err, 'Unable to verify your email. Please try again.')
            );
        } finally {
            setSubmitting(false);
        }
    };

    const handleResend = async () => {
        if (cooldown > 0 || resending) return;
        setResending(true);
        setError('');
        try {
            await endpoints.auth.resendVerification({ email: email.trim() });
            setCooldown(60);
            showNotice('A new verification code has been sent to your email.');
        } catch (err) {
            setError(getErrorMessage(err, 'Unable to resend the verification code.'));
            if (isApiErrorCode(err, 'RATE_LIMITED')) setCooldown(60);
        } finally {
            setResending(false);
        }
    };

    const handleForgot = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const trimmedEmail = email.trim();
        if (!trimmedEmail || !EMAIL_PATTERN.test(trimmedEmail)) {
            setFieldErrors({ email: 'Enter a valid email address.' });
            return;
        }
        setFieldErrors({});
        setError('');
        setSubmitting(true);
        try {
            await endpoints.auth.forgotPassword({ email: trimmedEmail });
            showNotice(
                `If an account exists for ${trimmedEmail}, we've sent a password reset link. Check your inbox and spam folder.`
            );
        } catch (err) {
            const mapped = getFieldErrors(err);
            if (Object.keys(mapped).length > 0) setFieldErrors(mapped);
            setError(getErrorMessage(err, 'Unable to send a reset link. Please try again.'));
        } finally {
            setSubmitting(false);
        }
    };

    const copy = MODE_COPY[mode];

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
                            {copy.title}
                        </h2>
                        <p className="mt-2.5 text-[15px] text-[#3d2b1c] sm:text-base">
                            {copy.subtitle}
                        </p>
                    </div>

                    {mode === 'login' && (
                        <form onSubmit={handleLogin} className="mt-6 space-y-4" noValidate>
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
                                        aria-invalid={Boolean(fieldErrors.email)}
                                        required
                                    />
                                </div>
                                {fieldErrors.email && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.email}
                                    </p>
                                )}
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
                                        aria-invalid={Boolean(fieldErrors.password)}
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
                                {fieldErrors.password && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.password}
                                    </p>
                                )}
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
                                    onClick={() => switchMode('forgot')}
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
                                <p
                                    role="status"
                                    className="rounded-xl bg-[#efe4c8] px-3 py-2 text-xs font-medium text-[#6b5638]">
                                    {notice}
                                </p>
                            )}

                            <Button
                                type="submit"
                                disabled={submitting}
                                className="mt-1 h-14 w-full rounded-full bg-[#a5140d] text-base font-bold text-white shadow-[0_16px_36px_-14px_rgba(120,10,5,0.9)] hover:bg-[#8d100a] sm:text-lg [&_svg]:size-5">
                                <LogIn className="h-5 w-5" aria-hidden="true" />
                                {submitting ? 'Logging in…' : 'Log In'}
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
                                    onClick={() => switchMode('register')}
                                    className="font-bold text-[#a5140d] underline decoration-1 underline-offset-4 transition-colors hover:text-[#7d0d08]">
                                    Sign Up
                                </button>
                            </p>
                        </form>
                    )}

                    {mode === 'register' && (
                        <form onSubmit={handleRegister} className="mt-6 space-y-4" noValidate>
                            <div>
                                <Label htmlFor="register-name" className="sr-only">
                                    Full name
                                </Label>
                                <div className="relative">
                                    <UserRound
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="register-name"
                                        type="text"
                                        autoComplete="name"
                                        value={fullName}
                                        onChange={(event) => setFullName(event.target.value)}
                                        placeholder="Full name"
                                        className={INPUT_NO_RIGHT_ICON_CLASS}
                                        required
                                    />
                                </div>
                                {fieldErrors.fullName && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.fullName}
                                    </p>
                                )}
                            </div>

                            <div>
                                <Label htmlFor="register-email" className="sr-only">
                                    Email address
                                </Label>
                                <div className="relative">
                                    <Mail
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="register-email"
                                        type="email"
                                        autoComplete="email"
                                        value={email}
                                        onChange={(event) => setEmail(event.target.value)}
                                        placeholder="Email address"
                                        className={INPUT_NO_RIGHT_ICON_CLASS}
                                        required
                                    />
                                </div>
                                {fieldErrors.email && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.email}
                                    </p>
                                )}
                            </div>

                            <div>
                                <Label htmlFor="register-phone" className="sr-only">
                                    Phone number
                                </Label>
                                <div className="relative">
                                    <Phone
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="register-phone"
                                        type="tel"
                                        autoComplete="tel"
                                        value={phone}
                                        onChange={(event) => setPhone(event.target.value)}
                                        placeholder="Phone number (optional)"
                                        className={INPUT_NO_RIGHT_ICON_CLASS}
                                    />
                                </div>
                                {fieldErrors.phone && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.phone}
                                    </p>
                                )}
                            </div>

                            <div>
                                <Label htmlFor="register-gender" className="sr-only">
                                    Gender
                                </Label>
                                <Select
                                    value={gender}
                                    onValueChange={(value) => setGender(value as Gender)}>
                                    <SelectTrigger
                                        id="register-gender"
                                        className={cn(INPUT_NO_RIGHT_ICON_CLASS, 'pl-12 text-left')}>
                                        <SelectValue placeholder="Gender (optional)" />
                                    </SelectTrigger>
                                    <SelectContent>
                                        <SelectItem value="female">Female</SelectItem>
                                        <SelectItem value="male">Male</SelectItem>
                                        <SelectItem value="other">Other</SelectItem>
                                    </SelectContent>
                                </Select>
                            </div>

                            <div>
                                <Label htmlFor="register-password" className="sr-only">
                                    Password
                                </Label>
                                <div className="relative">
                                    <Lock
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="register-password"
                                        type={showPassword ? 'text' : 'password'}
                                        autoComplete="new-password"
                                        value={password}
                                        onChange={(event) => setPassword(event.target.value)}
                                        placeholder="Password (8+ chars, letter & number)"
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
                                {fieldErrors.password && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.password}
                                    </p>
                                )}
                            </div>

                            <div>
                                <Label htmlFor="register-confirm-password" className="sr-only">
                                    Confirm password
                                </Label>
                                <div className="relative">
                                    <Lock
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="register-confirm-password"
                                        type={showPassword ? 'text' : 'password'}
                                        autoComplete="new-password"
                                        value={confirmPassword}
                                        onChange={(event) => setConfirmPassword(event.target.value)}
                                        placeholder="Confirm password"
                                        className={INPUT_NO_RIGHT_ICON_CLASS}
                                        required
                                    />
                                </div>
                                {fieldErrors.confirmPassword && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.confirmPassword}
                                    </p>
                                )}
                            </div>

                            {error && (
                                <p role="alert" className="text-xs font-semibold text-[#a5140d]">
                                    {error}
                                </p>
                            )}

                            <Button
                                type="submit"
                                disabled={submitting}
                                className="mt-1 h-14 w-full rounded-full bg-[#a5140d] text-base font-bold text-white shadow-[0_16px_36px_-14px_rgba(120,10,5,0.9)] hover:bg-[#8d100a] sm:text-lg [&_svg]:size-5">
                                <UserRound className="h-5 w-5" aria-hidden="true" />
                                {submitting ? 'Creating account…' : 'Create Account'}
                            </Button>

                            <p className="pt-1 text-center text-sm text-[#4a3726]">
                                Already have an account?{' '}
                                <button
                                    type="button"
                                    onClick={() => switchMode('login')}
                                    className="font-bold text-[#a5140d] underline decoration-1 underline-offset-4 transition-colors hover:text-[#7d0d08]">
                                    Log In
                                </button>
                            </p>
                        </form>
                    )}

                    {mode === 'verify' && (
                        <form onSubmit={handleVerify} className="mt-6 space-y-4" noValidate>
                            <p className="rounded-xl bg-[#efe4c8] px-3 py-2 text-center text-xs font-medium text-[#6b5638]">
                                We sent a 6-digit code to{' '}
                                <span className="font-bold text-[#3b2b1c]">{email.trim()}</span>
                            </p>

                            <div>
                                <Label htmlFor="verify-code" className="sr-only">
                                    Verification code
                                </Label>
                                <div className="relative">
                                    <ShieldCheck
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="verify-code"
                                        type="text"
                                        inputMode="numeric"
                                        autoComplete="one-time-code"
                                        maxLength={6}
                                        value={code}
                                        onChange={(event) =>
                                            setCode(event.target.value.replace(/\D/g, '').slice(0, 6))
                                        }
                                        placeholder="6-digit code"
                                        className={cn(
                                            INPUT_NO_RIGHT_ICON_CLASS,
                                            'tracking-[0.35em] placeholder:tracking-normal'
                                        )}
                                        required
                                    />
                                </div>
                                {fieldErrors.code && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.code}
                                    </p>
                                )}
                            </div>

                            {error && (
                                <p role="alert" className="text-xs font-semibold text-[#a5140d]">
                                    {error}
                                </p>
                            )}
                            {notice && (
                                <p
                                    role="status"
                                    className="rounded-xl bg-[#efe4c8] px-3 py-2 text-xs font-medium text-[#6b5638]">
                                    {notice}
                                </p>
                            )}

                            <Button
                                type="submit"
                                disabled={submitting}
                                className="mt-1 h-14 w-full rounded-full bg-[#a5140d] text-base font-bold text-white shadow-[0_16px_36px_-14px_rgba(120,10,5,0.9)] hover:bg-[#8d100a] sm:text-lg [&_svg]:size-5">
                                <ShieldCheck className="h-5 w-5" aria-hidden="true" />
                                {submitting ? 'Verifying…' : 'Verify & Continue'}
                            </Button>

                            <div className="flex flex-col items-center gap-2 pt-1 text-sm text-[#4a3726]">
                                <button
                                    type="button"
                                    onClick={handleResend}
                                    disabled={cooldown > 0 || resending}
                                    className="font-bold text-[#a5140d] underline decoration-1 underline-offset-4 transition-colors hover:text-[#7d0d08] disabled:cursor-not-allowed disabled:text-[#9c8c72] disabled:no-underline">
                                    {resending
                                        ? 'Sending…'
                                        : cooldown > 0
                                          ? `Resend code in ${cooldown}s`
                                          : 'Resend verification code'}
                                </button>
                                <button
                                    type="button"
                                    onClick={() => switchMode('login')}
                                    className="inline-flex items-center gap-1.5 text-xs font-semibold text-[#6b5638] hover:text-[#3b2b1c]">
                                    <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
                                    Back to login
                                </button>
                            </div>
                        </form>
                    )}

                    {mode === 'forgot' && (
                        <form onSubmit={handleForgot} className="mt-6 space-y-4" noValidate>
                            <div>
                                <Label htmlFor="forgot-email" className="sr-only">
                                    Email address
                                </Label>
                                <div className="relative">
                                    <Mail
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="forgot-email"
                                        type="email"
                                        autoComplete="email"
                                        value={email}
                                        onChange={(event) => setEmail(event.target.value)}
                                        placeholder="Email address"
                                        className={INPUT_NO_RIGHT_ICON_CLASS}
                                        required
                                    />
                                </div>
                                {fieldErrors.email && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.email}
                                    </p>
                                )}
                            </div>

                            {error && (
                                <p role="alert" className="text-xs font-semibold text-[#a5140d]">
                                    {error}
                                </p>
                            )}
                            {notice && (
                                <p
                                    role="status"
                                    className="rounded-xl bg-[#efe4c8] px-3 py-2 text-xs font-medium text-[#6b5638]">
                                    {notice}
                                </p>
                            )}

                            <Button
                                type="submit"
                                disabled={submitting}
                                className="mt-1 h-14 w-full rounded-full bg-[#a5140d] text-base font-bold text-white shadow-[0_16px_36px_-14px_rgba(120,10,5,0.9)] hover:bg-[#8d100a] sm:text-lg [&_svg]:size-5">
                                <KeyRound className="h-5 w-5" aria-hidden="true" />
                                {submitting ? 'Sending…' : 'Send Reset Link'}
                            </Button>

                            <div className="flex items-center justify-center pt-1">
                                <button
                                    type="button"
                                    onClick={() => switchMode('login')}
                                    className="inline-flex items-center gap-1.5 text-sm font-bold text-[#a5140d] underline decoration-1 underline-offset-4 hover:text-[#7d0d08]">
                                    <ArrowLeft className="h-4 w-4" aria-hidden="true" />
                                    Back to login
                                </button>
                            </div>
                        </form>
                    )}
                </div>
            </div>
        </div>
    );
};

export default LoginForm;
