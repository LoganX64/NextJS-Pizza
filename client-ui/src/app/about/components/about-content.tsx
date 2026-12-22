'use client';

import Image from 'next/image';
import Link from 'next/link';
import {
    ArrowRight,
    Facebook,
    Heart,
    Instagram,
    Mail,
    MapPin,
    Phone,
    Youtube,
} from 'lucide-react';

import { Button } from '@/components/ui/button';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { cn } from '@/lib/utils';

const DEFAULT_TAGLINE = 'Crafted with Passion, Baked with Tradition.';

const socialDefinitions = [
    { key: 'instagram', label: 'Instagram', Icon: Instagram },
    { key: 'facebook', label: 'Facebook', Icon: Facebook },
    { key: 'youtube', label: 'YouTube', Icon: Youtube },
];

function Eyebrow({ children, className }: { children: React.ReactNode; className?: string }) {
    return (
        <p
            className={cn(
                'flex items-center gap-3 text-xs font-bold uppercase tracking-[0.22em] text-basil sm:text-sm',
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

function BasilLeavesIcon() {
    return (
        <svg viewBox="0 0 40 40" className="h-9 w-9 text-basil" fill="none" aria-hidden="true">
            <path
                d="M17 31C11 26 9 18 14 10C21 13 24 21 20 31"
                fill="currentColor"
            />
            <path
                d="M15 15L17 28M15 19L12.5 17M16.5 23L13 21.5"
                stroke="#fffcf6"
                strokeWidth="1.4"
                strokeLinecap="round"
            />
            <path
                d="M19 31C19 20 24 11 33 7C33 17 28 26 19 31Z"
                fill="currentColor"
                stroke="#fffcf6"
                strokeWidth="1.4"
                strokeLinejoin="round"
            />
            <path
                d="M21 29L29.5 11.5M24.5 21.5L22.5 17.5M27 16.5L29.5 18.5"
                stroke="#fffcf6"
                strokeWidth="1.4"
                strokeLinecap="round"
            />
        </svg>
    );
}

function WoodFiredOvenIcon() {
    return (
        <svg viewBox="0 0 44 40" className="h-9 w-10 text-primary" fill="none" aria-hidden="true">
            <path
                d="M7 33A15 15 0 0 1 37 33"
                stroke="currentColor"
                strokeWidth="6"
                strokeLinecap="butt"
                strokeDasharray="4.5 2.2"
            />
            <path
                d="M11 33A11 11 0 0 1 33 33"
                stroke="currentColor"
                strokeWidth="2.2"
            />
            <path
                d="M22 14C24.5 18 28 20.5 28 25.5C28 29 25.3 32 22 32C18.7 32 16 29 16 25.5C16 22 18.2 19.8 19.5 18C20 20 21 20.5 21.5 19.5C22 18 21.8 16 22 14Z"
                fill="currentColor"
            />
            <path
                d="M22 22.5C23.4 24.5 24.5 26 24.5 28C24.5 29.6 23.4 31 22 31C20.6 31 19.5 29.6 19.5 28C19.5 26.2 20.8 24.5 22 22.5Z"
                fill="#fffcf6"
            />
        </svg>
    );
}

const values = [
    {
        key: 'ingredients',
        icon: <BasilLeavesIcon />,
        title: 'Fresh Ingredients',
        copy: 'Only the best, always.',
    },
    {
        key: 'wood-fired',
        icon: <WoodFiredOvenIcon />,
        title: 'Wood-Fired Goodness',
        copy: 'Authentic taste, every time.',
    },
    {
        key: 'love',
        icon: <Heart className="h-9 w-9 text-primary" strokeWidth={1.75} />,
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

export function AboutContent() {
    const { config } = useSiteConfig();
    const { restaurant } = config;
    const restaurantName = restaurant.name || 'Pizzaiolo';

    const tagline = restaurant.tagline?.trim() || DEFAULT_TAGLINE;
    const isDefaultTagline = tagline === DEFAULT_TAGLINE;

    const addressLines = [
        restaurant.addressLine1,
        restaurant.addressLine2,
        [restaurant.city, restaurant.postalCode].filter(Boolean).join(' '),
    ].filter((line): line is string => Boolean(line && line.trim()));

    const socialLinks = config.socialLinks ?? {};
    const socials = socialDefinitions
        .map(({ key, label, Icon }) => ({ label, href: socialLinks[key], Icon }))
        .filter((social): social is { label: string; href: string; Icon: typeof Instagram } =>
            Boolean(social.href)
        );

    return (
        <>
            {/* Hero */}
            <section className="relative isolate overflow-hidden bg-cream">
                <div className="relative min-h-[420px] overflow-hidden sm:min-h-[480px] lg:min-h-[540px]">
                    <Image
                        src="/icons/images/scenes/Roman Pizzeria Pizza-Making Scene.png"
                        alt={`${restaurantName} chef sprinkling cheese over a fresh pizza with the Colosseum in the background`}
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
                            <Eyebrow>Our Story</Eyebrow>
                            <h1 className="mt-5 font-display text-[clamp(3rem,7vw,5.5rem)] font-bold italic leading-[0.95] tracking-tight text-[#1b3b24]">
                                About <span className="text-primary">Us</span>
                            </h1>
                            <svg
                                aria-hidden="true"
                                viewBox="0 0 260 14"
                                fill="none"
                                preserveAspectRatio="none"
                                className="mt-3 h-2.5 w-52 sm:h-3 sm:w-72"
                            >
                                <path
                                    d="M2 8C54 4 102 4 142 7"
                                    stroke="#2f7d4f"
                                    strokeWidth="5"
                                    strokeLinecap="round"
                                />
                                <path
                                    d="M142 7C182 10 220 9 258 6"
                                    stroke="#b11a12"
                                    strokeWidth="5"
                                    strokeLinecap="round"
                                />
                            </svg>
                            <p className="mt-6 max-w-md font-display text-lg italic text-foreground/80 sm:text-xl lg:text-[1.6rem]">
                                {tagline}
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
            <section className="relative z-20 isolate overflow-x-clip bg-cream pt-12 sm:pt-14 lg:pt-16">
                <div className="container relative pb-10 sm:pb-12">
                    <div className="relative">
                        <Image
                            src="/icons/images/scenes/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="pointer-events-none absolute left-1/2 top-1/2 hidden w-[50%] max-w-[580px] -translate-x-1/2 -translate-y-1/2 opacity-25 mix-blend-multiply [mask-image:linear-gradient(to_bottom,black_70%,transparent)] md:block"
                        />

                        <div className="grid items-center gap-12 lg:grid-cols-[1.15fr_0.85fr] lg:gap-16">
                            <div className="relative z-10 max-w-xl">
                                <Eyebrow>Our Brand</Eyebrow>
                                <h2 className="mt-4 font-display text-4xl font-bold leading-[1.05] tracking-tight text-foreground sm:text-5xl">
                                    The <span className="italic text-primary">{restaurantName}</span> Story
                                </h2>
                                <div className="mt-6 space-y-4 text-base leading-relaxed text-foreground/75 sm:text-[1.05rem]">
                                    <p>
                                        {restaurant.description ||
                                            `At ${restaurantName}, we believe pizza is more than just food — it's a celebration of good taste, great company, and Italian heritage. Inspired by traditional recipes and crafted with the finest ingredients, we bring you pizzas that are fresh, flavorful, and made with love.`}
                                    </p>
                                    <p>
                                        From our wood-fired oven to your table, every pizza is a promise of
                                        quality, taste, and tradition.
                                    </p>
                                </div>
                                <Button asChild size="lg" className="mt-8 h-auto rounded-full px-7 py-3.5 text-base font-bold">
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
                                            src="/icons/images/scenes/Rustic Wood-Fired Pizza Feast.png"
                                            alt="Wood-fired margherita pizza in front of a roaring brick oven"
                                            fill
                                            sizes="(min-width: 1024px) 540px, 92vw"
                                            className="object-cover"
                                        />
                                    </div>
                                </div>
                                <Image
                                    src="/icons/illustrations/tomato.png"
                                    alt=""
                                    width={188}
                                    height={150}
                                    className="pointer-events-none absolute -bottom-4 right-0 w-32 rotate-[-8deg] drop-shadow-[0_14px_18px_rgba(62,36,16,0.35)] sm:-bottom-6 sm:-right-8 sm:w-44 lg:w-48"
                                />
                            </div>
                        </div>
                    </div>

                </div>

                {/* Full-width wavy ivory values band */}
                <div className="relative z-20 mt-4 bg-[#fffcf6] py-7 sm:py-9">
                    <svg
                        aria-hidden="true"
                        viewBox="0 0 1440 28"
                        preserveAspectRatio="none"
                        className="pointer-events-none absolute inset-x-0 -top-4 h-5 w-full fill-[#fffcf6]"
                    >
                        <path d="M0 16C260 4 520 2 760 12C1020 22 1240 16 1440 8V28H0Z" />
                    </svg>
                    <svg
                        aria-hidden="true"
                        viewBox="0 0 1440 28"
                        preserveAspectRatio="none"
                        className="pointer-events-none absolute inset-x-0 -bottom-4 z-20 h-5 w-full fill-[#fffcf6] drop-shadow-[0_4px_10px_rgba(62,36,16,0.06)]"
                    >
                        <path d="M0 0H1440V12C1220 22 980 8 740 16C520 23 360 6 180 12C90 15 40 12 0 8Z" />
                    </svg>

                    <div className="container">
                        <dl className="grid grid-cols-2 gap-y-8 lg:grid-cols-4">
                            {values.map((value) => (
                                <div
                                    key={value.key}
                                    className="flex flex-col items-center px-3 text-center lg:border-l lg:border-[#e7d5b5]/80 lg:first:border-l-0"
                                >
                                    <div className="flex h-11 w-11 items-center justify-center">{value.icon}</div>
                                    <dt className="mt-2.5 font-display text-lg font-bold text-[#1b3b24] sm:text-xl">
                                        {value.title}
                                    </dt>
                                    <dd className="mt-1 text-xs text-muted-foreground sm:text-sm">{value.copy}</dd>
                                </div>
                            ))}
                        </dl>
                    </div>
                </div>
            </section>

            {/* Our Promise */}
            <section className="relative z-10 isolate overflow-hidden bg-cream">
                <div
                    aria-hidden="true"
                    className="pointer-events-none absolute bottom-0 left-0 top-1 hidden w-[42%] [mask-image:linear-gradient(to_right,black_68%,transparent)] lg:block"
                >
                    <Image
                        src="/icons/images/scenes/Rustic Tomatoes, Basil, and Olive Oil.png"
                        alt=""
                        fill
                        sizes="42vw"
                        className="object-cover object-[55%_top]"
                    />
                </div>

                <div
                    aria-hidden="true"
                    className="pointer-events-none absolute inset-y-0 right-0 hidden w-[38%] [mask-image:linear-gradient(to_left,black_68%,transparent)] lg:block"
                >
                    <Image
                        src="/icons/images/scenes/Sepia Italian Café with Vintage Vespa.png"
                        alt=""
                        fill
                        sizes="38vw"
                        className="object-cover object-[68%_top] mix-blend-multiply opacity-85"
                    />
                </div>

                <div className="container relative z-10 py-12 sm:py-16 lg:py-20">
                    <div className="mx-auto max-w-xl lg:ml-[38%] lg:max-w-lg xl:ml-[40%]">
                        <Eyebrow>Our Promise</Eyebrow>
                        <h2 className="mt-4 font-display text-3xl font-bold leading-[1.1] tracking-tight text-foreground sm:text-4xl lg:text-[2.6rem]">
                            {isDefaultTagline ? (
                                <>
                                    Crafted with <span className="italic text-primary">Passion</span>,{' '}
                                    <br className="hidden sm:block" />
                                    Baked with <span className="italic text-primary">Tradition.</span>
                                </>
                            ) : (
                                tagline
                            )}
                        </h2>
                        <p className="mt-5 text-base leading-relaxed text-foreground/75 sm:text-[1.05rem]">
                            At {restaurantName}, we combine traditional Italian recipes with a modern touch
                            to give you an unforgettable dining experience. Whether it&apos;s a casual meal
                            or a special gathering, our pizzas are always made to bring people together.
                        </p>

                        <div className="mt-6 space-y-2.5 text-sm text-foreground/75 sm:text-[0.95rem]">
                            {addressLines.length > 0 && (
                                <p className="flex items-start gap-2.5">
                                    <MapPin
                                        className="mt-0.5 h-4 w-4 shrink-0 text-basil"
                                        aria-hidden="true"
                                    />
                                    <span>{addressLines.join(', ')}</span>
                                </p>
                            )}
                            <p className="flex items-start gap-2.5">
                                <Phone className="mt-0.5 h-4 w-4 shrink-0 text-basil" aria-hidden="true" />
                                <a
                                    href={`tel:${restaurant.phone.replace(/\s+/g, '')}`}
                                    className="transition-colors hover:text-primary"
                                >
                                    {restaurant.phone}
                                </a>
                            </p>
                            <p className="flex items-start gap-2.5">
                                <Mail className="mt-0.5 h-4 w-4 shrink-0 text-basil" aria-hidden="true" />
                                <a
                                    href={`mailto:${restaurant.email}`}
                                    className="break-all transition-colors hover:text-primary"
                                >
                                    {restaurant.email}
                                </a>
                            </p>
                        </div>

                        {socials.length > 0 && (
                            <div className="mt-5 flex items-center gap-3">
                                {socials.map(({ label, href, Icon }) => (
                                    <Link
                                        key={label}
                                        href={href}
                                        aria-label={label}
                                        className="flex h-9 w-9 items-center justify-center rounded-full border border-basil/30 bg-white text-basil transition-colors hover:bg-basil hover:text-white"
                                        {...(href.startsWith('http')
                                            ? { target: '_blank', rel: 'noreferrer' }
                                            : {})}
                                    >
                                        <Icon className="h-4 w-4" aria-hidden="true" />
                                    </Link>
                                ))}
                            </div>
                        )}

                        <Button asChild size="lg" className="mt-8 h-auto rounded-full px-7 py-3.5 text-base font-bold">
                            <Link href="/#menu">
                                Order Now
                                <ArrowRight aria-hidden="true" />
                            </Link>
                        </Button>
                    </div>

                    <div className="mt-10 grid gap-4 sm:grid-cols-2 lg:hidden">
                        <div className="relative aspect-[16/10] overflow-hidden rounded-2xl">
                            <Image
                                src="/icons/images/scenes/Rustic Tomatoes, Basil, and Olive Oil.png"
                                alt="Rustic tomatoes, fresh basil, and a bottle of olive oil on a wooden table"
                                fill
                                sizes="92vw"
                                className="object-cover"
                            />
                        </div>
                        <div className="relative aspect-[16/10] overflow-hidden rounded-2xl">
                            <Image
                                src="/icons/images/scenes/Sepia Italian Café with Vintage Vespa.png"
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

export default AboutContent;
