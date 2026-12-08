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
        <div className="container flex items-center justify-between py-24">
          <div>
            <h1 className="text-7xl font-black font-sans leading-2">
              Super Delicioous pizza in
              <span className="text-primary"> Only 45 Minutes</span>
            </h1>
            <p className="text-2xl mt-8 max-w-lg leading-snug">
              Enjoy a free Meal if Your Order
            </p>
            <Button className="mt-8 text-lg rounded-full py-7 px-6 font-bold">
              Get your pizza now
            </Button>
          </div>
          <div >
            <Image alt="pizza-min" src={'/pizza-main.png'} width={400} height={400}></Image>
          </div>
        </div>
      </section>
      <PopularItems items={popularItems} />
      <section id="menu" aria-labelledby="menu-heading" className="scroll-mt-6 bg-white">
        <div className="container py-16">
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
              <TabsList>
                <TabsTrigger value="all" className="text-md">All</TabsTrigger>
                <TabsTrigger value="veg" className="text-md">Veg</TabsTrigger>
                <TabsTrigger value="non-veg" className="text-md">Non-Veg</TabsTrigger>
                <TabsTrigger value="beverages" className="text-md">Beverages</TabsTrigger>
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
