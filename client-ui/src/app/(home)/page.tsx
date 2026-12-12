import { ArrowRight, Pizza } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import Image from "next/image";
import { ProductCard } from "./components/ProductCard";
import { PopularItem, PopularItems } from "./components/popular-items";
import { SimpleProductCard } from "./components/simple-product-card";
import { beverages, products } from "@/data/menu";
import { getSiteUrl, SITE_DESCRIPTION, SITE_NAME } from "@/lib/site";

const vegPizzas = products.filter((product) => product.isVeg);
const nonVegPizzas = products.filter((product) => !product.isVeg);

const popularPicks: { id: string; tag: string }[] = [
  { id: 'margherita', tag: 'Bestseller' },
  { id: 'pepperoni', tag: 'Bestseller' },
  { id: 'farmhouse', tag: 'Family Pick' },
  { id: 'four-cheese', tag: 'Extra Cheesy' },
  { id: 'bbq-chicken', tag: 'Must Try' },
  { id: 'paneer-tikka', tag: 'Veg Favourite' },
];

const popularItems: PopularItem[] = popularPicks.flatMap(({ id, tag }) => {
  const product = products.find((item) => item.id === id);
  return product ? [{ product, tag }] : [];
});

export default function Home() {
  const siteUrl = getSiteUrl();
  const restaurantJsonLd = {
    "@context": "https://schema.org",
    "@type": "Restaurant",
    name: SITE_NAME,
    description: SITE_DESCRIPTION,
    url: siteUrl,
    image: `${siteUrl}/og-image.png`,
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

      <section className="bg-background pb-8 pt-4 sm:pb-10 sm:pt-6 lg:pb-12">
        <div className="relative isolate flex min-h-[560px] w-full items-end overflow-hidden bg-stone-950 sm:min-h-[640px] lg:min-h-[720px] lg:items-center">
          <Image
            src="/Video/hero/pizza-hero-poster.jpg"
            alt=""
            fill
            priority
            sizes="100vw"
            className="object-cover object-center lg:object-right"
          />
          <video
            className="absolute inset-0 h-full w-full object-cover object-center lg:object-right motion-reduce:hidden"
            autoPlay
            muted
            loop
            playsInline
            preload="auto"
            poster="/Video/hero/pizza-hero-poster.jpg"
            aria-hidden="true"
            tabIndex={-1}
          >
            <source media="(max-width: 767px)" src="/Video/hero/pizza-hero-mobile.mp4" type="video/mp4" />
            <source src="/Video/hero/pizza-hero.mp4" type="video/mp4" />
          </video>
          <div
            aria-hidden="true"
            className="absolute inset-0 bg-gradient-to-t from-stone-950/90 via-stone-950/45 to-transparent lg:bg-gradient-to-r lg:from-stone-950/90 lg:via-stone-950/50 lg:to-transparent"
          />
          <div className="container relative z-10 py-10 sm:py-14">
            <div className="max-w-xl">
              <p className="text-xs font-bold uppercase tracking-[0.16em] text-amber-200/95 sm:text-sm">
                Crafted with Passion, Baked with Tradition.
              </p>
              <h1 className="mt-3 font-display text-4xl font-bold leading-[1.1] tracking-tight text-white sm:text-5xl lg:text-6xl">
                Super Delicious Pizza in{" "}
                <span className="italic text-amber-300">Only 45 Minutes</span>
              </h1>
              <p className="mt-4 max-w-md text-base leading-relaxed text-stone-200 sm:mt-5 sm:text-lg">
                Get a free meal if your order takes more than 45 minutes.
              </p>
              <Button
                asChild
                size="lg"
                className="mt-7 h-auto rounded-xl px-7 py-3.5 text-base font-bold sm:mt-8"
              >
                <a href="#menu">
                  <Pizza className="text-amber-300" aria-hidden="true" />
                  Get your pizza now
                  <ArrowRight aria-hidden="true" />
                </a>
              </Button>
            </div>
          </div>
        </div>
      </section>
      <PopularItems items={popularItems} />
      <section id="menu" aria-labelledby="menu-heading" className="scroll-mt-6 bg-white">
        <div className="container py-12 sm:py-16">
          <Tabs defaultValue="all">
            <div className="flex flex-col gap-6 lg:flex-row lg:items-end lg:justify-between">
              <div className="max-w-xl">
                <h2 id="menu-heading" className="text-3xl font-black tracking-tight text-foreground sm:text-4xl">
                  Full Menu
                </h2>
                <p className="mt-2 text-sm text-muted-foreground sm:text-base">
                  Browse every wood-fired pizza and chilled beverage, customized just the way you like.
                </p>
              </div>
              <TabsList className="w-fit max-w-full overflow-x-auto scrollbar-hide">
                <TabsTrigger value="all" className="text-sm sm:text-base">All</TabsTrigger>
                <TabsTrigger value="veg" className="text-sm sm:text-base">Veg</TabsTrigger>
                <TabsTrigger value="non-veg" className="text-sm sm:text-base">Non-Veg</TabsTrigger>
                <TabsTrigger value="beverages" className="text-sm sm:text-base">Beverages</TabsTrigger>
              </TabsList>
            </div>
            <TabsContent value="all" className="mt-8">
              <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {
                  products.map((product) => (
                    <ProductCard product={product} key={product.id} />
                  ))}
              </div>
            </TabsContent>
            <TabsContent value="veg" className="mt-8">
              <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {
                  vegPizzas.map((product) => (
                    <ProductCard product={product} key={product.id} />
                  ))}
              </div>
            </TabsContent>
            <TabsContent value="non-veg" className="mt-8">
              <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {
                  nonVegPizzas.map((product) => (
                    <ProductCard product={product} key={product.id} />
                  ))}
              </div>
            </TabsContent>
            <TabsContent value="beverages" className="mt-8">
              <div className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {
                  beverages.map((beverage) => (
                    <SimpleProductCard product={beverage} category="beverage" key={beverage.id} />
                  ))}
              </div>
            </TabsContent>
          </Tabs>

        </div>
      </section>
    </>
  );
}
