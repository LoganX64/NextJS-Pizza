import Link from 'next/link';
import { Facebook, Instagram, Mail, MapPin, Phone, Youtube } from 'lucide-react';

import Logo from './logo';

const quickLinks = [
    { label: 'Menu', href: '/#menu' },
    { label: 'About Us', href: '/about' },
    { label: 'Contact Us', href: '/contact' },
    { label: 'Cart', href: '/cart' },
    { label: 'Login', href: '/login' },
];

const openingHours = [
    { label: 'Monday - Thursday', value: '11:00 AM - 11:00 PM' },
    { label: 'Friday - Saturday', value: '11:00 AM - 12:00 AM' },
    { label: 'Sunday', value: '12:00 PM - 10:00 PM' },
];

const socialLinks = [
    { label: 'Instagram', href: '#', Icon: Instagram },
    { label: 'Facebook', href: '#', Icon: Facebook },
    { label: 'YouTube', href: '#', Icon: Youtube },
];

const Footer = () => {
    return (
        <footer className="border-t-4 border-primary bg-basil pb-16 text-basil-foreground md:pb-0">
            <div className="container py-12">
                <div className="grid grid-cols-1 gap-x-8 gap-y-10 sm:grid-cols-2 xl:grid-cols-12">
                    <div className="sm:col-span-2 xl:col-span-4">
                        <div className="inline-flex rounded-xl bg-cream px-3 py-1.5 shadow-sm">
                            <Logo className="h-12 sm:h-14" />
                        </div>
                        <p className="mt-4 max-w-sm text-white/85">
                            Crafted with Passion, Baked with Tradition. Hot, fresh wood-fired pizza delivered in 45 minutes.
                        </p>
                        <div className="mt-6 flex items-center gap-x-3">
                            {socialLinks.map(({ label, href, Icon }) => (
                                <Link
                                    key={label}
                                    href={href}
                                    aria-label={label}
                                    className="flex h-9 w-9 items-center justify-center rounded-full border border-white/30 transition-colors hover:bg-cream hover:text-basil"
                                >
                                    <Icon className="h-4 w-4" />
                                </Link>
                            ))}
                        </div>
                    </div>

                    <div className="xl:col-span-2">
                        <h3 className="text-lg font-bold">Quick Links</h3>
                        <ul className="mt-4 space-y-2.5 text-white/80">
                            {quickLinks.map((link) => (
                                <li key={link.label}>
                                    <Link href={link.href} className="transition-colors hover:text-white hover:underline">
                                        {link.label}
                                    </Link>
                                </li>
                            ))}
                        </ul>
                    </div>

                    <div className="xl:col-span-3">
                        <h3 className="text-lg font-bold">Opening Hours</h3>
                        <ul className="mt-4 space-y-2.5">
                            {openingHours.map((slot) => (
                                <li
                                    key={slot.label}
                                    className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5 whitespace-nowrap text-sm sm:flex-nowrap"
                                >
                                    <span className="text-white/80">{slot.label}</span>
                                    <span className="font-medium">{slot.value}</span>
                                </li>
                            ))}
                        </ul>
                    </div>

                    <div className="sm:col-span-2 xl:col-span-3">
                        <h3 className="text-lg font-bold">Get in Touch</h3>
                        <ul className="mt-4 space-y-2.5 text-white/80">
                            <li className="flex items-start gap-x-3">
                                <Phone className="mt-1 h-4 w-4 shrink-0" />
                                <span>+91 9800 098 998</span>
                            </li>
                            <li className="flex items-start gap-x-3">
                                <Mail className="mt-1 h-4 w-4 shrink-0" />
                                <span>hello@pizzaiolo.com</span>
                            </li>
                            <li className="flex items-start gap-x-3">
                                <MapPin className="mt-1 h-4 w-4 shrink-0" />
                                <span>
                                    12 Slice Street, Sector 21
                                    <br />
                                    New Delhi 110001
                                </span>
                            </li>
                        </ul>
                    </div>
                </div>
            </div>

            <div className="border-t border-white/20">
                <div className="container flex flex-col items-center justify-between gap-2 py-5 text-sm text-white/85 sm:flex-row">
                    <p>&copy; {new Date().getFullYear()} Pizzaiolo. All rights reserved.</p>
                    <p>Free delivery on orders above &#8377;499</p>
                </div>
            </div>
        </footer>
    );
};

export default Footer;
