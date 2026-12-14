import type { Metadata } from 'next';
import Image from 'next/image';
import Link from 'next/link';
import { ArrowRight, Flame, Heart, Leaf } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { cn } from '@/lib/utils';

export const metadata: Metadata = {
    title: 'About Us',
    description:
        'At Pizzaiolo, we bring the love of Italian pizza-making to the heart of Delhi. Crafted with Passion, Baked with Tradition.',
};

function Eyebrow({ children, className }: { children: React.ReactNode; className?: string }) {
    return (
        <p
            className={cn(
                'flex items-center gap-3 text-xs font-bold uppercase tracking-[0.22em] text-primary sm:text-sm',
                className
            )}
        >
            <span aria-hidden="true" className="flex items-center gap-1.5">
                <span className="h-px w-5 bg-current opacity-50 sm:w-7" />
                <span className="h-1.5 w-1.5 rotate-45 border border-current opacity-70" />
            </span>
            {children}
            <span aria-hidden="true" className="flex items-center gap-1.5">
                <span className="h-1.5 w-1.5 rotate-45 border border-current opacity-70" />
                <span className="h-px w-5 bg-current opacity-50 sm:w-7" />
            </span>
        </p>
    );
}

function ItalianFlag({ className }: { className?: string }) {
    return (
        <span
            aria-hidden="true"
            className={cn(
                'flex h-9 w-9 overflow-hidden rounded-full ring-1 ring-foreground/10',
                className
            )}
        >
            <span className="h-full w-1/3 bg-basil" />
            <span className="h-full w-1/3 bg-cream" />
            <span className="h-full w-1/3 bg-primary" />
        </span>
    );
}

const values = [
    {
        key: 'ingredients',
        icon: <Leaf className="h-9 w-9 text-basil" strokeWidth={1.5} />,
        title: 'Fresh Ingredients',
        copy: 'Only the best, always.',
    },
    {
        key: 'wood-fired',
        icon: <Flame className="h-9 w-9 text-primary" strokeWidth={1.5} />,
        title: 'Wood-Fired Goodness',
        copy: 'Authentic taste, every time.',
    },
    {
        key: 'love',
        icon: <Heart className="h-9 w-9 fill-primary/15 text-primary" strokeWidth={1.5} />,
        title: 'Made with Love',
        copy: 'Because you deserve the best.',
    },
    {
        key: 'heritage',
        icon: <ItalianFlag />,
        title: 'Italian Heritage',
        copy: 'A tradition we cherish.',
    },
];

export default function AboutPage() {
    return (
        <>
            {/* Hero */}
            <section className="relative isolate overflow-hidden bg-cream">
                <div className="relative min-h-[420px] overflow-hidden sm:min-h-[480px] lg:min-h-[540px]">
                    <Image
                        src="/Roman Pizzeria Pizza-Making Scene.png"
                        alt="Pizzaiolo chef sprinkling cheese over a fresh pizza with the Colosseum in the background"
                        fill
                        priority
                        sizes="100vw"
                        className="object-cover object-[64%_center] sm:object-center"
                    />
                    <div
                        aria-hidden="true"
                        className="absolute inset-0 bg-gradient-to-t from-cream via-cream/85 to-cream/30 sm:bg-gradient-to-r sm:from-cream sm:via-cream/65 sm:to-transparent"
                    />

                    <div className="container relative z-10 flex min-h-[420px] items-center pb-16 pt-10 sm:min-h-[480px] sm:pb-20 sm:pt-12 lg:min-h-[540px]">
                        <div className="max-w-2xl">
                            <Eyebrow className="text-basil">Our Story</Eyebrow>
                            <h1 className="mt-5 font-display text-[clamp(3rem,7vw,5.5rem)] font-bold leading-[0.95] tracking-tight text-foreground">
                                About{' '}
                                <span className="relative inline-block pr-2 italic text-primary">
                                    Us
                                    <svg
                                        aria-hidden="true"
                                        viewBox="0 0 220 26"
                                        fill="none"
                                        preserveAspectRatio="none"
                                        className="absolute -bottom-3 left-0 h-4 w-[112%] sm:h-5"
                                    >
                                        <path
                                            d="M2 7C52 17 128 19 176 8"
                                            stroke="#2f7d4f"
                                            strokeWidth="6"
                                            strokeLinecap="round"
                                        />
                                        <path
                                            d="M26 15C86 5 158 5 216 13"
                                            stroke="#b11a12"
                                            strokeWidth="7"
                                            strokeLinecap="round"
                                        />
                                    </svg>
                                </span>
                            </h1>
                            <p className="mt-9 max-w-md font-display text-lg italic text-foreground/80 sm:text-xl lg:text-[1.6rem]">
                                A slice of Italy, right here in Delhi.
                            </p>
                        </div>
                    </div>
                </div>

                <svg
                    aria-hidden="true"
                    viewBox="0 0 1440 84"
                    preserveAspectRatio="none"
                    className="absolute inset-x-0 bottom-0 z-20 h-10 w-full fill-cream sm:h-14 lg:h-20"
                >
                    <path d="M0 30C170 66 370 70 570 50C770 30 1010 4 1250 14C1360 19 1412 30 1440 38V84H0Z" />
                </svg>
            </section>

            {/* The Pizzaiolo Story */}
            <section className="relative isolate overflow-hidden bg-cream pb-12 pt-12 sm:pb-16 sm:pt-14 lg:pt-16">
                <div className="container relative">
                    <div className="relative">
                        <Image
                            src="/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="pointer-events-none absolute left-1/2 top-1/2 hidden w-[50%] max-w-[580px] -translate-x-1/2 -translate-y-1/2 opacity-25 mix-blend-multiply [mask-image:linear-gradient(to_bottom,black_70%,transparent)] md:block"
                        />

                        <div className="grid items-center gap-12 lg:grid-cols-[1.15fr_0.85fr] lg:gap-16">
                            <div className="relative z-10 max-w-xl">
                                <Eyebrow>Our Brand</Eyebrow>
                                <h2 className="mt-4 font-display text-4xl font-bold leading-[1.05] tracking-tight text-foreground sm:text-5xl">
                                    The <span className="italic text-primary">Pizzaiolo</span> Story
                                </h2>
                                <div className="mt-6 space-y-4 text-base leading-relaxed text-foreground/75 sm:text-[1.05rem]">
                                    <p>
                                        At Pizzaiolo, we believe pizza is more than just food — it&apos;s a
                                        celebration of good taste, great company, and Italian heritage. Inspired
                                        by traditional recipes and crafted with the finest ingredients, we bring
                                        you pizzas that are fresh, flavorful, and made with love.
                                    </p>
                                    <p>
                                        From our wood-fired oven to your table, every pizza is a promise of
                                        quality, taste, and tradition.
                                    </p>
                                </div>
                                <Button asChild size="lg" className="mt-8 h-auto px-7 py-3.5 text-base font-bold">
                                    <Link href="/#menu">
                                        Our Menu
                                        <ArrowRight aria-hidden="true" />
                                    </Link>
                                </Button>
                            </div>

                            <div className="relative z-10 mx-auto w-full max-w-xl lg:ml-auto lg:max-w-[520px] xl:max-w-[540px]">
                                <div className="rotate-[2.5deg] rounded-[4px] border-[10px] border-white bg-white shadow-[0_28px_60px_-28px_rgba(62,36,16,0.6)] sm:border-[12px]">
                                    <div className="relative aspect-[4/3] overflow-hidden">
                                        <Image
                                            src="/Rustic Wood-Fired Pizza Feast.png"
                                            alt="Wood-fired margherita pizza in front of a roaring brick oven"
                                            fill
                                            sizes="(min-width: 1024px) 540px, 92vw"
                                            className="object-cover"
                                        />
                                    </div>
                                </div>
                                <Image
                                    src="/icon/collection-2/tomato.png"
                                    alt=""
                                    width={188}
                                    height={150}
                                    className="pointer-events-none absolute -bottom-9 right-0 w-24 rotate-[-8deg] drop-shadow-[0_14px_18px_rgba(62,36,16,0.35)] sm:-bottom-10 sm:-right-6 sm:w-32"
                                />
                            </div>
                        </div>
                    </div>

                    <dl className="relative z-10 mt-14 grid grid-cols-2 gap-y-9 border-t border-primary/15 pt-9 sm:mt-20 sm:pt-11 lg:grid-cols-4">
                        {values.map((value) => (
                            <div
                                key={value.key}
                                className="flex flex-col items-center px-3 text-center lg:border-l lg:border-primary/15 lg:first:border-l-0"
                            >
                                <div className="flex h-11 w-11 items-center justify-center">{value.icon}</div>
                                <dt className="mt-2.5 font-display text-lg font-bold text-foreground sm:text-xl">
                                    {value.title}
                                </dt>
                                <dd className="mt-1 text-xs text-muted-foreground sm:text-sm">{value.copy}</dd>
                            </div>
                        ))}
                    </dl>
                </div>
            </section>

            {/* Our Promise */}
            <section className="relative isolate overflow-hidden bg-cream">
                <div aria-hidden="true" className="pointer-events-none absolute inset-y-0 right-0 hidden w-[38%] lg:block">
                    <Image
                        src="/Sepia Italian Café with Vintage Vespa.png"
                        alt=""
                        fill
                        sizes="38vw"
                        className="object-cover object-[68%_58%]"
                    />
                    <div className="absolute inset-0 bg-gradient-to-r from-cream via-cream/40 to-transparent" />
                    <div className="absolute inset-x-0 top-0 h-16 bg-gradient-to-b from-cream to-transparent" />
                    <div className="absolute inset-x-0 bottom-0 h-16 bg-gradient-to-t from-cream to-transparent" />
                </div>

                <div className="container relative z-10 py-12 sm:py-16 lg:py-20">
                    <div className="grid items-center gap-10 lg:grid-cols-[1.1fr_1.05fr_0.85fr] lg:gap-10">
                        <div className="relative aspect-[4/3] overflow-hidden rounded-2xl shadow-[0_24px_50px_-30px_rgba(62,36,16,0.55)] lg:rounded-[1.75rem]">
                            <Image
                                src="/Rustic Tomatoes, Basil, and Olive Oil.png"
                                alt="Rustic tomatoes, fresh basil, and a bottle of olive oil on a wooden table"
                                fill
                                sizes="(min-width: 1024px) 440px, 92vw"
                                className="object-cover"
                            />
                        </div>

                        <div className="lg:max-w-xl">
                            <Eyebrow>Our Promise</Eyebrow>
                            <h2 className="mt-4 font-display text-3xl font-bold leading-[1.1] tracking-tight text-foreground sm:text-4xl lg:text-[2.6rem]">
                                Crafted with <span className="italic text-primary">Passion</span>,{' '}
                                <br className="hidden sm:block" />
                                Baked with <span className="italic text-primary">Tradition.</span>
                            </h2>
                            <p className="mt-5 text-base leading-relaxed text-foreground/75 sm:text-[1.05rem]">
                                At Pizzaiolo, we combine traditional Italian recipes with a modern touch to give
                                you an unforgettable dining experience. Whether it&apos;s a casual meal or a
                                special gathering, our pizzas are always made to bring people together.
                            </p>
                            <Button asChild size="lg" className="mt-8 h-auto px-7 py-3.5 text-base font-bold">
                                <Link href="/#menu">
                                    Order Now
                                    <ArrowRight aria-hidden="true" />
                                </Link>
                            </Button>
                        </div>

                        <div className="hidden lg:block" />
                    </div>

                    <div className="mt-10 aspect-[16/9] overflow-hidden rounded-2xl sm:rounded-3xl lg:hidden">
                        <div className="relative h-full w-full">
                            <Image
                                src="/Sepia Italian Café with Vintage Vespa.png"
                                alt="Sepia sketch of an Italian café with a vintage Vespa and the Colosseum"
                                fill
                                sizes="92vw"
                                className="object-cover"
                            />
                        </div>
                    </div>
                </div>
            </section>
        </>
    );
}
