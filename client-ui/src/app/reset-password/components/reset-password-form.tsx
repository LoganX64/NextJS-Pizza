'use client';

import { useMemo, useState } from 'react';
import Image from 'next/image';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { CheckCircle2, Eye, EyeOff, KeyRound, Lock } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import { endpoints } from '@/lib/api';
import { getErrorMessage, getFieldErrors, isApiErrorCode } from '@/lib/errors';
import { cn } from '@/lib/utils';

const INPUT_CLASS =
    'h-[52px] w-full rounded-2xl border border-[#dccdaa] bg-[#fbf5e6] pl-12 pr-12 text-[15px] text-[#3b2b1c] shadow-[inset_0_1px_2px_rgba(120,90,40,0.08)] outline-none transition-colors placeholder:text-[#9c8c72] focus:border-[#b11a12]/60 focus:ring-2 focus:ring-[#b11a12]/20 sm:h-14';

function isValidPassword(password: string): boolean {
    return (
        password.length >= 8 &&
        password.length <= 200 &&
        /[A-Za-z]/.test(password) &&
        /\d/.test(password)
    );
}

export function ResetPasswordForm() {
    const searchParams = useSearchParams();
    const token = useMemo(() => searchParams.get('token')?.trim() ?? '', [searchParams]);

    const [newPassword, setNewPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [showPassword, setShowPassword] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [error, setError] = useState('');
    const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
    const [done, setDone] = useState(false);

    const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const nextErrors: Record<string, string> = {};
        if (!token) nextErrors.token = 'This reset link is missing its token.';
        if (!isValidPassword(newPassword)) {
            nextErrors.newPassword =
                'Password must be 8 to 200 characters and include a letter and a number.';
        }
        if (confirmPassword !== newPassword) {
            nextErrors.confirmPassword = 'Passwords do not match.';
        }
        setFieldErrors(nextErrors);
        if (Object.keys(nextErrors).length > 0) return;

        setError('');
        setSubmitting(true);
        try {
            await endpoints.auth.resetPassword({ token, newPassword });
            setDone(true);
            setNewPassword('');
            setConfirmPassword('');
        } catch (err) {
            const mapped = getFieldErrors(err);
            if (Object.keys(mapped).length > 0) setFieldErrors(mapped);
            setError(
                isApiErrorCode(err, 'VALIDATION_ERROR') && mapped.token
                    ? 'This reset link is invalid or has expired. Please request a new one.'
                    : getErrorMessage(err, 'Unable to reset your password. Please try again.')
            );
        } finally {
            setSubmitting(false);
        }
    };

    return (
        <div className="relative w-full max-w-[460px]">
            <div className="relative overflow-hidden rounded-[26px] border border-[#e6d6b3] bg-[#f8f0dc] p-6 shadow-[0_40px_100px_-30px_rgba(15,5,0,0.75)] sm:p-8">
                <Image
                    src="/icons/brand/colosseum-cutout.png"
                    alt=""
                    width={1519}
                    height={986}
                    aria-hidden="true"
                    className="pointer-events-none absolute -right-14 top-4 w-[360px] max-w-none opacity-[0.16] sm:-right-16 sm:top-2 sm:w-[420px]"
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
                        <h1 className="mt-3 font-display text-[2.25rem] font-semibold leading-none tracking-tight text-[#174a28] sm:text-[2.5rem]">
                            Reset Password
                        </h1>
                        <p className="mt-2.5 text-[15px] text-[#3d2b1c] sm:text-base">
                            Choose a new password for your account
                        </p>
                    </div>

                    {done ? (
                        <div className="mt-6 rounded-2xl border border-[#dccdaa] bg-[#fbf5e6] p-6 text-center">
                            <CheckCircle2 className="mx-auto h-9 w-9 text-[#2f7d4f]" aria-hidden="true" />
                            <p className="mt-3 text-sm font-semibold text-[#3b2b1c]">
                                Your password has been updated.
                            </p>
                            <p className="mt-1 text-xs text-[#8a7a62]">
                                Sign in with your new password to continue.
                            </p>
                            <Button
                                asChild
                                className="mt-5 h-11 w-full rounded-full bg-[#a5140d] px-6 font-bold text-white hover:bg-[#8d100a]">
                                <Link href="/login">Go to Login</Link>
                            </Button>
                        </div>
                    ) : (
                        <form onSubmit={handleSubmit} className="mt-6 space-y-4" noValidate>
                            {!token && (
                                <p
                                    role="alert"
                                    className="rounded-xl bg-[#fbe4e0] px-3 py-2 text-xs font-semibold text-[#a5140d]">
                                    This reset link is missing its token. Request a new reset link
                                    from the login page.
                                </p>
                            )}

                            <div>
                                <Label htmlFor="reset-password" className="sr-only">
                                    New password
                                </Label>
                                <div className="relative">
                                    <Lock
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="reset-password"
                                        type={showPassword ? 'text' : 'password'}
                                        autoComplete="new-password"
                                        value={newPassword}
                                        onChange={(event) => setNewPassword(event.target.value)}
                                        placeholder="New password"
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
                                <p className="mt-1.5 text-[11px] text-[#8a7a62]">
                                    At least 8 characters with a letter and a number.
                                </p>
                                {fieldErrors.newPassword && (
                                    <p className="mt-1.5 text-xs font-semibold text-[#a5140d]">
                                        {fieldErrors.newPassword}
                                    </p>
                                )}
                            </div>

                            <div>
                                <Label htmlFor="reset-confirm-password" className="sr-only">
                                    Confirm new password
                                </Label>
                                <div className="relative">
                                    <Lock
                                        className="pointer-events-none absolute left-4 top-1/2 h-5 w-5 -translate-y-1/2 text-[#8a7355]"
                                        aria-hidden="true"
                                    />
                                    <input
                                        id="reset-confirm-password"
                                        type={showPassword ? 'text' : 'password'}
                                        autoComplete="new-password"
                                        value={confirmPassword}
                                        onChange={(event) => setConfirmPassword(event.target.value)}
                                        placeholder="Confirm new password"
                                        className={cn(INPUT_CLASS, 'pr-4')}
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
                                disabled={submitting || !token}
                                className="mt-1 h-14 w-full rounded-full bg-[#a5140d] text-base font-bold text-white shadow-[0_16px_36px_-14px_rgba(120,10,5,0.9)] hover:bg-[#8d100a] sm:text-lg [&_svg]:size-5">
                                <KeyRound className="h-5 w-5" aria-hidden="true" />
                                {submitting ? 'Updating…' : 'Update Password'}
                            </Button>

                            <p className="pt-1 text-center text-sm text-[#4a3726]">
                                <Link
                                    href="/login"
                                    className="font-bold text-[#a5140d] underline decoration-1 underline-offset-4 transition-colors hover:text-[#7d0d08]">
                                    Back to login
                                </Link>
                            </p>
                        </form>
                    )}
                </div>
            </div>
        </div>
    );
}
