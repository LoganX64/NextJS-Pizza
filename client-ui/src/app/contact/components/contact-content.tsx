'use client';

import type { ReactNode } from 'react';
import Image from 'next/image';
import Link from 'next/link';
import type { LucideIcon } from 'lucide-react';
import { ArrowRight, Clock, Mail, MapPin, Phone, Store } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { groupOpeningHours } from '@/lib/format';
import { ContactForm } from './contact-form';
import { SectionHeading } from './section-heading';

export function ContactContent() {
    const { config } = useSiteConfig();
    const { restaurant } = config;

    const hours = groupOpeningHours(config.openingHours);

    const addressLines = [
        [restaurant.addressLine1, restaurant.addressLine2].filter(Boolean).join(', '),
        [restaurant.city, restaurant.postalCode].filter(Boolean).join(' '),
    ].filter((line): line is string => Boolean(line && line.trim()));

    const mapQuery =
        [
            restaurant.addressLine1,
            restaurant.addressLine2,
            restaurant.city,
            restaurant.state,
            restaurant.postalCode,
            restaurant.country && restaurant.country !== 'IN' ? restaurant.country : 'India',
        ]
            .filter((part): part is string => Boolean(part && part.trim()))
            .join(', ') || 'New Delhi';

    const mapEmbedUrl = `https://www.google.com/maps?q=${encodeURIComponent(
        mapQuery
    )}&z=14&output=embed`;

    const contactDetails: {
        label: string;
        value?: ReactNode;
        note?: ReactNode;
        Icon: LucideIcon;
    }[] = [
        {
            label: 'Phone',
            value: restaurant.phone,
            note: config.isOpenNow ? 'Open now for orders' : 'Currently closed — call during opening hours',
            Icon: Phone,
        },
        {
            label: 'Email',
            value: restaurant.email,
            note: "We'll reply within 24 hours.",
            Icon: Mail,
        },
        {
            label: 'Address',
            value: (
                <>
                    {addressLines.map((line, index) => (
                        <span key={`${line}-${index}`} className="block">
                            {line}
                        </span>
                    ))}
                </>
            ),
            Icon: MapPin,
        },
        {
            label: 'Opening Hours',
            note:
                hours.length > 0 ? (
                    <>
                        {hours.map((slot) => (
                            <span key={slot.label} className="block">
                                {slot.label}: {slot.value}
                            </span>
                        ))}
                    </>
                ) : (
                    'Please call us for opening hours.'
                ),
            Icon: Clock,
        },
    ];

    return (
        <>
            {/* Hero */}
            <section className="relative isolate overflow-hidden bg-stone-950">
                <div className="relative min-h-[440px] overflow-hidden sm:min-h-[500px] lg:min-h-[600px]">
                    <Image
                        src="/icons/images/scenes/Wood-Fired Pizza Pull.png"
                        alt="Cheese pull from a wood-fired pizza in front of a roaring oven"
                        fill
                        priority
                        sizes="100vw"
                        className="object-cover object-[78%_center] sm:object-[70%_center]"
                    />
                    <div
                        aria-hidden="true"
                        className="absolute inset-0 bg-gradient-to-r from-stone-950/95 via-stone-950/75 to-stone-950/15 sm:via-stone-950/55"
                    />
                    <div
                        aria-hidden="true"
                        className="absolute inset-0 bg-gradient-to-t from-stone-950/60 via-transparent to-transparent sm:hidden"
                    />

                    <div className="container relative z-10 flex min-h-[440px] items-center py-14 sm:min-h-[500px] sm:py-16 lg:min-h-[600px]">
                        <div className="max-w-xl">
                            <p className="flex items-center gap-3 text-[11px] font-bold uppercase tracking-[0.28em] text-amber-300 sm:text-sm">
                                <span aria-hidden="true" className="h-px w-6 bg-current opacity-70 sm:w-10" />
                                Get in Touch
                                <span aria-hidden="true" className="h-px w-6 bg-current opacity-70 sm:w-10" />
                            </p>
                            <h1 className="mt-5 font-display text-[clamp(3rem,8vw,5.5rem)] font-bold italic leading-[0.95] tracking-tight text-white">
                                Contact <span className="italic text-amber-300">Us</span>
                            </h1>
                            <p className="mt-6 max-w-md text-base leading-relaxed text-stone-200 sm:text-lg">
                                We&apos;d love to hear from you!
                                <br />
                                For orders, feedback, or any queries, feel free to reach out.
                            </p>
                            <Button asChild size="lg" className="mt-8 h-auto rounded-full px-7 py-3.5 text-base font-bold">
                                <Link href="#contact-form">
                                    Let&apos;s Talk
                                    <ArrowRight aria-hidden="true" />
                                </Link>
                            </Button>
                        </div>
                    </div>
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

            {/* Contact details + message */}
            <section className="relative isolate overflow-hidden bg-cream pb-20 pt-12 sm:pb-24 sm:pt-16 lg:pb-24 lg:pt-20 xl:py-20">
                <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
                    <div className="absolute -left-[26%] bottom-0 w-[56%] max-w-[640px] opacity-[0.3] mix-blend-multiply [mask-image:linear-gradient(to_top,black_55%,transparent)] xl:-left-[8%] xl:top-0 xl:w-[42%] xl:max-w-none xl:opacity-[0.3] 2xl:opacity-[0.42] xl:[mask-image:linear-gradient(to_bottom,black_55%,transparent)]">
                        <Image
                            src="/icons/images/scenes/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="h-auto w-full"
                        />
                    </div>
                    <div className="absolute -right-[28%] bottom-0 w-[56%] max-w-[640px] opacity-[0.28] mix-blend-multiply [mask-image:linear-gradient(to_top,black_55%,transparent)] xl:-right-[10%] xl:w-[42%] xl:max-w-none xl:opacity-[0.32] 2xl:opacity-[0.4]">
                        <Image
                            src="/icons/images/scenes/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="h-auto w-full"
                        />
                    </div>
                    <Image
                        src="/icons/illustrations/basil.png"
                        alt=""
                        width={235}
                        height={175}
                        className="absolute bottom-[14%] -left-8 w-32 drop-shadow-[0_12px_16px_rgba(62,36,16,0.28)] sm:w-44 lg:w-52"
                    />
                </div>

                <div className="container relative z-10">
                    <div className="mx-auto grid max-w-6xl gap-10 lg:grid-cols-[0.82fr_1.18fr] lg:gap-12">
                        <div className="relative">
                            <SectionHeading>Our Contact Details</SectionHeading>

                            <ul className="mt-7 space-y-3.5">
                                {contactDetails.map(({ label, value, note, Icon }) => (
                                    <li
                                        key={label}
                                        className="flex items-start gap-4 rounded-2xl border border-[#e7d5b5]/80 bg-[#fffcf6]/95 px-5 py-4 shadow-[0_18px_36px_-30px_rgba(62,36,16,0.75)] backdrop-blur-sm"
                                    >
                                        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-[0_10px_20px_-10px_rgba(177,26,18,0.9)]">
                                            <Icon className="h-5 w-5" aria-hidden="true" />
                                        </span>
                                        <div className="min-w-0 pt-0.5">
                                            <p className="text-[0.95rem] font-bold text-foreground">{label}</p>
                                            {value && (
                                                <p className="mt-1 text-sm font-semibold leading-snug text-foreground/85">
                                                    {value}
                                                </p>
                                            )}
                                            {note && (
                                                <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                                                    {note}
                                                </p>
                                            )}
                                        </div>
                                    </li>
                                ))}
                            </ul>
                        </div>

                        <div className="relative">
                            <Image
                                src="/icons/illustrations/basil.png"
                                alt=""
                                width={235}
                                height={175}
                                className="pointer-events-none absolute -right-4 -top-8 z-20 hidden w-16 rotate-12 drop-shadow-[0_14px_18px_rgba(62,36,16,0.3)] sm:block sm:w-24"
                            />
                            <ContactForm />
                        </div>
                    </div>
                </div>
            </section>

            {/* Visit us */}
            <section className="relative isolate overflow-hidden border-t border-[#e7d5b5]/70 bg-cream py-6 sm:py-8">
                <div
                    aria-hidden="true"
                    className="pointer-events-none absolute inset-y-0 right-0 hidden w-[42%] [mask-image:linear-gradient(to_right,transparent,black_22%)] lg:block"
                >
                    <Image
                        src="/icons/images/scenes/wood-fired-oven-sketch.jpg"
                        alt=""
                        fill
                        sizes="42vw"
                        className="scale-110 origin-bottom-right object-cover object-[right_85%] mix-blend-multiply"
                    />
                </div>
                <Image
                    src="/icons/illustrations/basil.png"
                    alt=""
                    width={120}
                    height={90}
                    aria-hidden="true"
                    className="pointer-events-none absolute bottom-1 right-[24%] z-20 hidden h-auto w-24 drop-shadow-[0_6px_10px_rgba(62,36,16,0.2)] lg:block"
                />

                <div className="container relative z-10">
                    <div className="mx-auto grid max-w-6xl items-center gap-6 lg:grid-cols-[1.15fr_0.85fr] lg:gap-10">
                        <div className="relative h-[200px] w-full overflow-hidden rounded-[1.5rem] border-4 border-white bg-[#e9e3d5] shadow-[0_24px_50px_-34px_rgba(62,36,16,0.55)] sm:h-[225px]">
                            <iframe
                                title={`Map showing ${restaurant.name} in ${
                                    restaurant.city || 'New Delhi'
                                }`}
                                src={mapEmbedUrl}
                                loading="lazy"
                                referrerPolicy="no-referrer-when-downgrade"
                                allowFullScreen
                                className="h-full w-full border-0"
                            />
                        </div>

                        <div className="lg:max-w-[300px]">
                            <SectionHeading>Visit Us</SectionHeading>
                            <p className="mt-2.5 text-sm text-foreground/80 sm:text-base">
                                Step in for a slice of happiness!
                            </p>

                            <div className="mt-4 flex items-center gap-3.5 rounded-2xl border border-[#e7d5b5]/80 bg-[#f5e7cc]/90 px-4 py-3.5 shadow-[0_18px_36px_-28px_rgba(62,36,16,0.5)]">
                                <Store className="h-7 w-7 shrink-0 text-[#8a4b24]" aria-hidden="true" />
                                <p className="text-sm font-semibold leading-snug text-foreground/85">
                                    {addressLines.map((line, index) => (
                                        <span key={`${line}-${index}`} className="block">
                                            {line}
                                        </span>
                                    ))}
                                </p>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
        </>
    );
}

export default ContactContent;
