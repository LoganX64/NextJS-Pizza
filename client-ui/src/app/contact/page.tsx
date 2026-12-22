import type { Metadata } from 'next';

import { ContactContent } from './components/contact-content';

export const metadata: Metadata = {
    title: 'Contact Us',
    description:
        'Get in touch with Pizzaiolo in New Delhi for orders, feedback, or opening hours.',
};

export default function ContactPage() {
    return <ContactContent />;
}
