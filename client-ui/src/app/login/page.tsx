import { Suspense } from 'react';
import type { Metadata } from 'next';
import Image from 'next/image';

import { LoginForm } from './components/login-form';
import LoginHero from './components/login-hero';

export const metadata: Metadata = {
    title: 'Login',
    description: 'Sign in to your Pizzaiolo account.',
    robots: {
        index: false,
        follow: true,
    },
};

export default function LoginPage() {
    return (
        <section className="relative isolate min-h-[100svh] overflow-hidden bg-[#2a1508] pb-16 pt-[108px] sm:pt-[128px] lg:pb-24 lg:pt-[140px]">
            <Image
                src="/icons/images/scenes/Rustic Wood-Fired Pizza Feast.png"
                alt=""
                fill
                priority
                sizes="100vw"
                className="-z-20 object-cover object-[50%_45%]"
            />
            <div
                aria-hidden="true"
                className="absolute inset-0 -z-10 bg-gradient-to-r from-[#1c0d03]/70 via-[#1c0d03]/25 to-[#1c0d03]/10"
            />
            <div
                aria-hidden="true"
                className="absolute inset-0 -z-10 bg-gradient-to-t from-[#150a02]/60 via-transparent to-transparent"
            />

            <div className="container relative z-10 flex flex-col gap-10 lg:flex-row lg:items-start lg:justify-between lg:gap-8">
                <LoginHero />
                <Suspense
                    fallback={
                        <div className="w-full max-w-[520px] rounded-[26px] border border-[#e6d6b3] bg-[#f8f0dc] p-8 text-center text-sm text-[#6b5638] lg:mt-10 lg:ml-auto lg:max-w-[460px]">
                            Loading…
                        </div>
                    }>
                    <LoginForm />
                </Suspense>
            </div>

            {/* Bottom tricolour ribbon with a faded Roman skyline. */}
            <div aria-hidden="true" className="pointer-events-none absolute inset-x-0 bottom-0 z-0">
                <div className="absolute bottom-2 right-0 h-24 w-[48%] opacity-[0.28] [mask-image:linear-gradient(to_left,black,transparent)] sm:h-28 lg:h-36 lg:w-[38%]">
                    <Image
                        src="/icons/brand/colosseum-cutout.png"
                        alt=""
                        fill
                        sizes="(min-width: 1024px) 38vw, 48vw"
                        className="object-contain object-right-bottom"
                    />
                </div>
                <svg
                    viewBox="0 0 1536 130"
                    preserveAspectRatio="none"
                    className="relative h-[72px] w-full sm:h-[84px]">
                    <path
                        d="M0 76C240 22 470 26 700 64C930 102 1210 110 1536 76"
                        fill="none"
                        stroke="#2f7d4f"
                        strokeWidth="4"
                    />
                    <path
                        d="M0 84C240 30 470 34 700 72C930 110 1210 118 1536 84"
                        fill="none"
                        stroke="#fffdf7"
                        strokeWidth="4"
                    />
                    <path
                        d="M0 92C240 38 470 42 700 80C930 118 1210 126 1536 92"
                        fill="none"
                        stroke="#b11a12"
                        strokeWidth="7"
                    />
                </svg>
            </div>
        </section>
    );
}
