'use client';

import { useSiteConfig } from '@/components/providers/site-config-provider';
import { getSiteUrl } from '@/lib/site';

/** Restaurant structured data built from the live site config. */
export function RestaurantJsonLd() {
  const { config } = useSiteConfig();
  const { restaurant } = config;
  const siteUrl = getSiteUrl();

  const jsonLd = {
    '@context': 'https://schema.org',
    '@type': 'Restaurant',
    name: restaurant.name,
    description: restaurant.description || restaurant.tagline,
    url: siteUrl,
    image: `${siteUrl}/icons/brand/og-image.png`,
    servesCuisine: 'Pizza',
    priceRange: '₹60 - ₹699',
    telephone: restaurant.phone,
    email: restaurant.email,
    address: {
      '@type': 'PostalAddress',
      streetAddress: [restaurant.addressLine1, restaurant.addressLine2]
        .filter(Boolean)
        .join(', '),
      addressLocality: restaurant.city,
      addressRegion: restaurant.state,
      postalCode: restaurant.postalCode,
      addressCountry: restaurant.country || 'IN',
    },
  };

  return (
    <script
      type="application/ld+json"
      dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd) }}
    />
  );
}

export default RestaurantJsonLd;
