import type { Metadata } from 'next';
import Image from 'next/image';
import Link from 'next/link';
import type { LucideIcon } from 'lucide-react';
import { ArrowRight, Clock, Mail, MapPin, Phone, Store } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { ContactForm } from './components/contact-form';
import { SectionHeading } from './components/section-heading';

export const metadata: Metadata = {
    title: 'Contact Us',
    description:
        'Get in touch with Pizzaiolo in New Delhi for orders, feedback, or opening hours.',
};

const MAP_EMBED_URL =
    'https://www.google.com/maps?q=Sector+21,+New+Delhi,+Delhi+110001&z=14&output=embed';
const DIRECTIONS_URL =
    'https://www.google.com/maps/dir/?api=1&destination=Sector+21,+New+Delhi,+Delhi+110001';

const contactDetails: {
    label: string;
    value?: React.ReactNode;
    note?: React.ReactNode;
    Icon: LucideIcon;
}[] = [
    {
        label: 'Phone',
        value: '+91 9800 098 998',
        note: 'Mon – Sun: 11:00 AM – 11:00 PM',
        Icon: Phone,
    },
    {
        label: 'Email',
        value: 'hello@pizzaiolo.com',
        note: "We'll reply within 24 hours.",
        Icon: Mail,
    },
    {
        label: 'Address',
        value: (
            <>
                12 Slice Street, Sector 21,
                <br />
                New Delhi 110001
            </>
        ),
        Icon: MapPin,
    },
    {
        label: 'Opening Hours',
        note: (
            <>
                Monday – Thursday: 11:00 AM – 11:00 PM
                <br />
                Friday – Saturday: 11:00 AM – 12:00 AM
                <br />
                Sunday: 12:00 PM – 10:00 PM
            </>
        ),
        Icon: Clock,
    },
];

export default function ContactPage() {
    return (
        <>
            {/* Hero */}
            <section className="relative isolate overflow-hidden bg-stone-950">
                <div className="relative min-h-[440px] overflow-hidden sm:min-h-[500px] lg:min-h-[600px]">
                    <Image
                        src="/Wood-Fired Pizza Pull.png"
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
                            <h1 className="mt-5 font-display text-[clamp(3rem,8vw,5.5rem)] font-bold leading-[0.95] tracking-tight text-white">
                                Contact <span className="italic text-amber-300">Us</span>
                            </h1>
                            <p className="mt-6 max-w-md text-base leading-relaxed text-stone-200 sm:text-lg">
                                We&apos;d love to hear from you!
                                <br />
                                For orders, feedback, or any queries, feel free to reach out.
                            </p>
                            <Button asChild size="lg" className="mt-8 h-auto px-7 py-3.5 text-base font-bold">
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
                            src="/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="h-auto w-full"
                        />
                    </div>
                    <div className="absolute -right-[28%] bottom-0 w-[56%] max-w-[640px] opacity-[0.28] mix-blend-multiply [mask-image:linear-gradient(to_top,black_55%,transparent)] xl:-right-[10%] xl:w-[42%] xl:max-w-none xl:opacity-[0.32] 2xl:opacity-[0.4]">
                        <Image
                            src="/Sepia Colosseum Watercolor Sketch-no bg.png"
                            alt=""
                            width={1536}
                            height={1024}
                            className="h-auto w-full"
                        />
                    </div>
                    <Image
                        src="/icon/basil.png"
                        alt=""
                        width={172}
                        height={120}
                        className="absolute bottom-3 left-[2%] w-16 -rotate-12 drop-shadow-[0_12px_16px_rgba(62,36,16,0.28)] sm:w-24"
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
                                        className="flex items-start gap-4 rounded-2xl border border-white/70 bg-white/85 px-5 py-4 shadow-[0_18px_36px_-30px_rgba(62,36,16,0.75)] backdrop-blur-sm"
                                    >
                                        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground shadow-[0_10px_20px_-10px_rgba(177,26,18,0.9)] ring-2 ring-white">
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
                                src="/icon/collection-2/basil.png"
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
            <section className="relative isolate overflow-hidden border-t border-[#e7d5b5]/70 bg-cream py-12 sm:py-16 lg:py-20">
                <div aria-hidden="true" className="pointer-events-none absolute inset-y-0 right-0 hidden w-[46%] lg:block">
                    <Image
                        src="/Rustic Wood-Fired Pizza Feast.png"
                        alt=""
                        fill
                        sizes="46vw"
                        className="object-cover object-[68%_60%]"
                    />
                    <div className="absolute inset-0 bg-gradient-to-r from-cream via-cream/80 to-cream/15" />
                    <div className="absolute inset-x-0 top-0 h-24 bg-gradient-to-b from-cream to-transparent" />
                    <div className="absolute inset-x-0 bottom-0 h-24 bg-gradient-to-t from-cream to-transparent" />
                </div>

                <div className="container relative z-10">
                    <div className="grid items-center gap-8 lg:grid-cols-[1.08fr_0.92fr] lg:gap-12">
                        <div className="relative aspect-[16/10] overflow-hidden rounded-[1.75rem] border-[6px] border-white bg-[#e9e3d5] shadow-[0_34px_70px_-40px_rgba(62,36,16,0.62)]">
                            <iframe
                                title="Map showing Pizzaiolo in New Delhi"
                                src={MAP_EMBED_URL}
                                loading="lazy"
                                referrerPolicy="no-referrer-when-downgrade"
                                allowFullScreen
                                className="h-full w-full border-0"
                            />
                        </div>

                        <div className="lg:max-w-md">
                            <SectionHeading>Visit Us</SectionHeading>
                            <p className="mt-4 text-base text-foreground/75 sm:text-lg">
                                Step in for a slice of happiness!
                            </p>

                            <div className="mt-5 flex items-start gap-4 rounded-2xl border border-white/80 bg-[#f4e7cd]/85 p-5 shadow-[0_22px_44px_-34px_rgba(62,36,16,0.8)]">
                                <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-white text-primary shadow-sm">
                                    <Store className="h-5 w-5" aria-hidden="true" />
                                </span>
                                <p className="text-sm font-semibold leading-relaxed text-foreground/85">
                                    12 Slice Street, Sector 21,
                                    <br />
                                    New Delhi 110001
                                </p>
                            </div>

                            <Button asChild variant="outline" className="mt-6 border-basil/30 bg-transparent font-bold text-basil hover:bg-basil hover:text-basil-foreground">
                                <a href={DIRECTIONS_URL} target="_blank" rel="noreferrer">
                                    <MapPin aria-hidden="true" />
                                    Get Directions
                                </a>
                            </Button>
                        </div>
                    </div>
                </div>

                <Image
                    src="/icon/collection-2/tomato.png"
                    alt=""
                    width={235}
                    height={175}
                    className="pointer-events-none absolute bottom-6 right-[6%] z-20 hidden w-20 rotate-6 drop-shadow-[0_14px_18px_rgba(62,36,16,0.3)] lg:block"
                />
            </section>
        </>
    );
}
