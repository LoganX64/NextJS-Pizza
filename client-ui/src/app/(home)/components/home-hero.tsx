'use client';

import Image from 'next/image';
import { ArrowRight, Pizza } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { useSiteConfig } from '@/components/providers/site-config-provider';

/** Home hero with delivery ETA and tagline driven by `/site/config`. */
export function HomeHero() {
    const { config } = useSiteConfig();
    const { restaurant, estimatedDeliveryMinutes, isAcceptingOrders } = config;
    const tagline = restaurant.tagline || 'Crafted with Passion, Baked with Tradition.';

    return (
        <section className="bg-background pb-8 pt-4 sm:pb-10 sm:pt-6 lg:pb-12">
            <div className="relative isolate flex min-h-[560px] w-full items-end overflow-hidden bg-stone-950 sm:min-h-[640px] lg:min-h-[720px] lg:items-center">
                <Image
                    src="/icons/videos/home-hero-poster.jpg"
                    alt=""
                    fill
                    priority
                    sizes="100vw"
                    className="object-cover object-center lg:object-right"
                />
                <video
                    className="absolute inset-0 h-full w-full object-cover object-center lg:object-right motion-reduce:hidden"
                    autoPlay
                    muted
                    loop
                    playsInline
                    preload="auto"
                    poster="/icons/videos/home-hero-poster.jpg"
                    aria-hidden="true"
                    tabIndex={-1}>
                    <source src="/icons/videos/home-hero.mp4" type="video/mp4" />
                </video>
                <div
                    aria-hidden="true"
                    className="absolute inset-0 bg-gradient-to-t from-stone-950/90 via-stone-950/45 to-transparent lg:bg-gradient-to-r lg:from-stone-950/90 lg:via-stone-950/50 lg:to-transparent"
                />
                <div className="container relative z-10 py-10 sm:py-14">
                    <div className="max-w-xl">
                        <p className="text-xs font-bold uppercase tracking-[0.16em] text-amber-200/95 sm:text-sm">
                            {tagline}
                        </p>
                        <h1 className="mt-3 font-display text-4xl font-bold leading-[1.1] tracking-tight text-white sm:text-5xl lg:text-6xl">
                            Super Delicious Pizza in{' '}
                            <span className="italic text-amber-300">
                                Only {estimatedDeliveryMinutes} Minutes
                            </span>
                        </h1>
                        <p className="mt-4 max-w-md text-base leading-relaxed text-stone-200 sm:mt-5 sm:text-lg">
                            Get a free meal if your order takes more than{' '}
                            {estimatedDeliveryMinutes} minutes.
                        </p>
                        {!isAcceptingOrders && (
                            <p
                                role="status"
                                className="mt-4 inline-flex rounded-full border border-amber-300/60 bg-amber-950/60 px-4 py-1.5 text-xs font-bold text-amber-100 sm:text-sm">
                                We&apos;re not accepting orders right now. Please check back during
                                opening hours.
                            </p>
                        )}
                        <Button
                            asChild
                            size="lg"
                            className="mt-7 h-auto rounded-xl px-7 py-3.5 text-base font-bold sm:mt-8">
                            <a href="#menu">
                                <Pizza className="text-amber-300" aria-hidden="true" />
                                Get your pizza now
                                <ArrowRight aria-hidden="true" />
                            </a>
                        </Button>
                    </div>
                </div>
            </div>
        </section>
    );
}
