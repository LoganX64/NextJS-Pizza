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

      <section className="bg-white">
        <div className="container flex flex-col items-center gap-10 py-12 text-center lg:flex-row lg:justify-between lg:py-24 lg:text-left">
          <div className="max-w-2xl">
            <h1 className="text-4xl font-black font-sans leading-tight sm:text-5xl lg:text-6xl xl:text-7xl">
              Super Delicioous pizza in
              <span className="text-primary"> Only 45 Minutes</span>
            </h1>
            <p className="mx-auto mt-5 max-w-lg text-lg leading-snug text-muted-foreground sm:mt-6 sm:text-xl lg:mx-0 lg:mt-8 lg:text-2xl lg:text-foreground">
              Enjoy a free Meal if Your Order
            </p>
            <Button asChild className="mt-6 rounded-full px-6 py-6 text-base font-bold sm:mt-8 sm:py-7 sm:text-lg">
              <a href="#menu">Get your pizza now</a>
            </Button>
          </div>
          <div className="shrink-0">
            <Image
              alt="pizza-min"
              src="/pizza-main.png"
              width={632}
              height={628}
              priority
              sizes="(min-width: 1280px) 400px, (min-width: 1024px) 380px, (min-width: 640px) 320px, 240px"
              className="h-auto w-[240px] sm:w-[320px] lg:w-[380px] xl:w-[400px]"
            />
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
