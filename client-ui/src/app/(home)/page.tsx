import { getSiteUrl, SITE_DESCRIPTION, SITE_NAME } from "@/lib/site";
import { HomeHero } from "./components/home-hero";
import { MenuSection } from "./components/menu-section";

export default function Home() {
  const siteUrl = getSiteUrl();
  const restaurantJsonLd = {
    "@context": "https://schema.org",
    "@type": "Restaurant",
    name: SITE_NAME,
    description: SITE_DESCRIPTION,
    url: siteUrl,
    image: `${siteUrl}/icons/brand/og-image.png`,
    servesCuisine: "Pizza",
    priceRange: "₹60 - ₹699",
    telephone: "+91 9800 098 998",
    email: "hello@pizzaiolo.com",
    address: {
      "@type": "PostalAddress",
      streetAddress: "12 Slice Street, Sector 21",
      addressLocality: "New Delhi",
      postalCode: "110001",
      addressCountry: "IN",
    },
  };

  return (
    <>
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: JSON.stringify(restaurantJsonLd) }}
      />
      <HomeHero />
      <MenuSection />
    </>
  );
}
