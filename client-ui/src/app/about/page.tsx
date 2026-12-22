import type { Metadata } from 'next';

import { AboutContent } from './components/about-content';

export const metadata: Metadata = {
    title: 'About Us',
    description:
        'At Pizzaiolo, we bring the love of Italian pizza-making to the heart of Delhi. Crafted with Passion, Baked with Tradition.',
};

export default function AboutPage() {
    return <AboutContent />;
}
