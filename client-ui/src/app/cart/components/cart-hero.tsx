import Image from 'next/image';

/** Full-width oven hero that opens the cart page. */
export function CartHero() {
    return (
        <section className="relative isolate overflow-hidden bg-stone-950">
            <div className="relative min-h-[320px] overflow-hidden sm:min-h-[390px] lg:min-h-[440px]">
                <Image
                    src="/icons/images/scenes/Wood-Fired Pizza Pull.png"
                    alt="Wood-fired pizza with a cheese pull in front of a roaring oven"
                    fill
                    priority
                    sizes="100vw"
                    className="object-cover object-[68%_center]"
                />
                <div
                    aria-hidden="true"
                    className="absolute inset-0 bg-gradient-to-r from-stone-950/95 via-stone-950/70 to-stone-950/10"
                />
                <div
                    aria-hidden="true"
                    className="absolute inset-0 bg-gradient-to-t from-stone-950/60 via-transparent to-transparent sm:hidden"
                />

                <div className="container relative z-10 flex min-h-[320px] flex-col justify-center py-16 sm:min-h-[390px] sm:py-20 lg:min-h-[440px]">
                    <div className="max-w-xl">
                        <h1 className="font-display text-[clamp(2.75rem,8vw,5.5rem)] font-bold italic leading-[0.95] tracking-tight text-white">
                            Your <span className="text-amber-300">Cart</span>
                        </h1>
                        <p className="mt-4 font-display text-lg italic leading-snug text-white/90 sm:mt-5 sm:text-2xl">
                            Good food is even better together!
                        </p>
                        <svg
                            aria-hidden="true"
                            viewBox="0 0 210 16"
                            fill="none"
                            preserveAspectRatio="none"
                            className="mt-4 h-3.5 w-48 sm:mt-5 sm:h-4 sm:w-72"
                        >
                            <path d="M2 6C56 13 130 14 184 7" stroke="#2f7d4f" strokeWidth="6" strokeLinecap="round" />
                            <path d="M156 13C170 14 187 13 208 10" stroke="#b11a12" strokeWidth="5" strokeLinecap="round" />
                        </svg>
                    </div>
                </div>

                <Image
                    src="/icons/illustrations/basil.png"
                    alt=""
                    width={220}
                    height={164}
                    className="pointer-events-none absolute bottom-4 right-0 z-20 hidden w-24 rotate-12 drop-shadow-[0_12px_18px_rgba(0,0,0,0.35)] sm:block lg:bottom-6 lg:right-[3%] lg:w-32"
                />
            </div>

            <svg
                aria-hidden="true"
                viewBox="0 0 1440 84"
                preserveAspectRatio="none"
                className="absolute inset-x-0 bottom-0 z-20 h-8 w-full fill-cream sm:h-12 lg:h-16"
            >
                <path d="M0 30C170 66 370 70 570 50C770 30 1010 4 1250 14C1360 19 1412 30 1440 38V84H0Z" />
            </svg>
        </section>
    );
}
