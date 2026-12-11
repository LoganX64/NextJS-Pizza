import type { Metadata } from 'next';
import { Clock, Mail, MapPin, Phone } from 'lucide-react';

import { Card } from '@/components/ui/card';
import { ContactForm } from './components/contact-form';

export const metadata: Metadata = {
    title: 'Contact Us',
    description:
        'Get in touch with Pizzaiolo in New Delhi for orders, feedback, or opening hours.',
};

const openingHours = [
    { day: 'Monday - Thursday', time: '11:00 AM - 11:00 PM' },
    { day: 'Friday - Saturday', time: '11:00 AM - 12:00 AM' },
    { day: 'Sunday', time: '12:00 PM - 10:00 PM' },
];

export default function ContactPage() {
    return (
        <>
            <section className="border-b border-border bg-cream/65 py-12 sm:py-16">
                <div className="container">
                    <div className="mx-auto max-w-2xl text-center">
                        <p className="text-xs font-bold uppercase tracking-[0.16em] text-basil sm:text-sm">
                            Get in Touch
                        </p>
                        <h1 className="mt-3 text-3xl font-black tracking-tight text-foreground sm:text-4xl lg:text-5xl">
                            Contact Us
                        </h1>
                        <p className="mt-3 text-base text-muted-foreground sm:text-lg">
                            Visit our kitchen in New Delhi or reach out anytime — we&apos;re always happy to help.
                        </p>
                    </div>
                </div>
            </section>

            <section className="bg-white py-12 sm:py-16">
                <div className="container">
                    <div className="mx-auto grid max-w-5xl grid-cols-1 gap-8 lg:grid-cols-[0.9fr_1.1fr]">
                        <div className="space-y-6">
                            <Card className="rounded-2xl border border-border bg-background/60 p-6 shadow-sm sm:p-7">
                                <h2 className="text-xl font-bold text-foreground">Pizzaiolo Kitchen</h2>
                                <ul className="mt-5 space-y-4 text-sm text-muted-foreground">
                                    <li className="flex items-start gap-3">
                                        <Phone className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                                        <div>
                                            <p className="font-semibold text-foreground">Phone</p>
                                            <p>+91 9800 098 998</p>
                                        </div>
                                    </li>
                                    <li className="flex items-start gap-3">
                                        <Mail className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                                        <div>
                                            <p className="font-semibold text-foreground">Email</p>
                                            <p>hello@pizzaiolo.com</p>
                                        </div>
                                    </li>
                                    <li className="flex items-start gap-3">
                                        <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-primary" />
                                        <div>
                                            <p className="font-semibold text-foreground">Address</p>
                                            <p>12 Slice Street, Sector 21, New Delhi 110001</p>
                                        </div>
                                    </li>
                                </ul>
                            </Card>

                            <Card className="rounded-2xl border border-border bg-background/60 p-6 shadow-sm sm:p-7">
                                <div className="flex items-center gap-2">
                                    <Clock className="h-4 w-4 text-basil" />
                                    <h2 className="text-lg font-bold text-foreground">Opening Hours</h2>
                                </div>
                                <ul className="mt-4 space-y-2.5 text-sm">
                                    {openingHours.map((slot) => (
                                        <li key={slot.day} className="flex items-center justify-between gap-4">
                                            <span className="text-muted-foreground">{slot.day}</span>
                                            <span className="font-semibold text-foreground">{slot.time}</span>
                                        </li>
                                    ))}
                                </ul>
                            </Card>
                        </div>

                        <ContactForm />
                    </div>
                </div>
            </section>
        </>
    );
}
