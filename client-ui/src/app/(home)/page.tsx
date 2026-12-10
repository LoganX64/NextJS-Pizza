import { ArrowRight, Clock, Flame, Truck } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import Image from "next/image";
import { ProductCard } from "./components/ProductCard";
import { PopularItem, PopularItems } from "./components/popular-items";
import { SimpleProductCard } from "./components/simple-product-card";
import { beverages, products } from "@/data/menu";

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
  return (
    <>

      <section className="bg-white py-4 sm:py-6 lg:py-8">
        <div className="container">
          <div className="relative isolate flex min-h-[500px] items-end overflow-hidden rounded-2xl border border-orange-100 bg-stone-900 p-3 shadow-sm sm:min-h-[540px] sm:p-6 lg:min-h-[560px] lg:items-center lg:p-10">
            <Image
              src="/Video/hero/pizza-hero-poster.jpg"
              alt=""
              fill
              priority
              sizes="(min-width: 1400px) 1336px, 95vw"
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
              className="absolute inset-0 bg-stone-950/15"
            />
            <div className="relative z-10 mt-44 w-full rounded-xl border border-orange-100/90 bg-white/95 p-5 shadow-xl shadow-stone-950/10 backdrop-blur-md sm:mt-48 sm:p-7 lg:mt-0 lg:max-w-[470px] lg:p-8">
              <span className="inline-flex items-center gap-1.5 rounded-full bg-primary px-3 py-1 text-[11px] font-bold uppercase tracking-wide text-primary-foreground">
                <Clock className="h-3.5 w-3.5" aria-hidden="true" />
                45-Minute Delivery
              </span>
              <h1 className="mt-4 text-3xl font-black leading-[1.1] tracking-tight text-foreground sm:text-4xl lg:text-[2.65rem]">
                Super Delicious Pizza in
                <span className="mt-1 block text-primary">Only 45 Minutes</span>
              </h1>
              <p className="mt-3.5 text-sm leading-relaxed text-muted-foreground sm:text-base">
                Hot from our wood-fired oven — get a free meal if your order takes over 45 minutes.
              </p>
              <div className="mt-6 flex flex-wrap items-center gap-4">
                <Button
                  asChild
                  size="lg"
                  className="h-auto rounded-full px-6 py-3.5 text-sm font-bold shadow-sm transition-all duration-150 hover:shadow-md sm:text-base"
                >
                  <a href="#menu">
                    <span>Get your pizza now</span>
                    <ArrowRight className="h-4 w-4" aria-hidden="true" />
                  </a>
                </Button>
                <a
                  href="#popular"
                  className="inline-flex items-center gap-1.5 rounded-full px-2 py-2 text-sm font-bold text-foreground transition-colors hover:text-primary"
                >
                  <span>Popular picks</span>
                  <ArrowRight className="h-4 w-4" aria-hidden="true" />
                </a>
              </div>
              <ul className="mt-6 flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-stone-100 pt-4 text-xs font-medium text-muted-foreground">
                <li className="inline-flex items-center gap-1.5">
                  <Flame className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                  <span>Baked fresh to order</span>
                </li>
                <li className="inline-flex items-center gap-1.5">
                  <Truck className="h-3.5 w-3.5 text-primary" aria-hidden="true" />
                  <span>Free delivery above &#8377;499</span>
                </li>
              </ul>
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
