import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import Image from "next/image";
import { Product, ProductCard } from "./components/ProductCard";
import { SimpleProductCard } from "./components/simple-product-card";

const products: Product[] = [
  {
    id: 'margherita',
    name: 'Margherita Pizza',
    description: 'Tomato, mozzarella and basil on a pizza base.',
    image: '/Pizza/Isolated%20Margherita%20Pizza%20Delight.png',
    price: 299,
    isVeg: true,
  },
  {
    id: 'pepperoni',
    name: 'Pepperoni Pizza',
    description: 'Spicy pepperoni, mozzarella and herbs on a pizza base.',
    image: '/Pizza/Classic%20Pepperoni%20Pizza%20Cutout.png',
    price: 399,
    isVeg: false,
  },
  {
    id: 'farmhouse',
    name: 'Farmhouse Pizza',
    description: 'Onion, capsicum, tomato and mushroom on a pizza base.',
    image: '/Pizza/Loaded%20Farmhouse%20Veggie%20Pizza%20Cutout.png',
    price: 349,
    isVeg: true,
  },
  {
    id: 'veggie-supreme',
    name: 'Veggie Supreme Pizza',
    description: 'Garden vegetables and cheese on a pizza base.',
    image: '/Pizza/Veggie%20Supreme%20Pizza%20Cutout.png',
    price: 379,
    isVeg: true,
  },
  {
    id: 'bbq-chicken',
    name: 'BBQ Chicken Pizza',
    description: 'Smoky BBQ chicken, onion and mozzarella on a pizza base.',
    image: '/Pizza/BBQ%20Chicken%20Pizza%20Cutout.png',
    price: 449,
    isVeg: false,
  },
  {
    id: 'chicken-tikka',
    name: 'Chicken Tikka Pizza',
    description: 'Tandoori chicken, onion and capsicum on a pizza base.',
    image: '/Pizza/Tandoori%20Chicken%20Pizza%20Cutout.png',
    price: 459,
    isVeg: false,
  },
  {
    id: 'paneer-tikka',
    name: 'Paneer Tikka Pizza',
    description: 'Marinated paneer, capsicum and onion on a pizza base.',
    image: '/Pizza/Tandoori%20Paneer%20Pizza%20Cutout.png',
    price: 429,
    isVeg: true,
  },
  {
    id: 'four-cheese',
    name: 'Four Cheese Pizza',
    description: 'Mozzarella, cheddar, parmesan and blue cheese on a pizza base.',
    image: '/Pizza/Gourmet%20Four-Cheese%20Pizza%20Cutout.png',
    price: 499,
    isVeg: true,
  },
  {
    id: 'hawaiian',
    name: 'Hawaiian Pizza',
    description: 'Ham, pineapple and mozzarella on a pizza base.',
    image: '/Pizza/Hawaiian%20Pizza%20on%20Transparent%20Background.png',
    price: 399,
    isVeg: false,
  },
  {
    id: 'mexican-fiesta',
    name: 'Mexican Fiesta Pizza',
    description: 'Jalapeno, corn, onion and capsicum on a pizza base.',
    image: '/Pizza/Mexican%20Fiesta%20Pizza%20Cutout.png',
    price: 419,
    isVeg: true,
  },
  {
    id: 'sicilian',
    name: 'Sicilian Pizza',
    description: 'Thick crust pizza with tomato, cheese and herbs.',
    image: '/Pizza/Sicilian%20Pizza%20with%20Roasted%20Tomatoes.png',
    price: 369,
    isVeg: true,
  },
  {
    id: 'marinara',
    name: 'Marinara Pizza',
    description: 'Tomato, garlic, oregano and olive oil on a pizza base.',
    image: '/Pizza/Charred%20Garlic%20Marinara%20Pizza.png',
    price: 279,
    isVeg: true,
  },
  {
    id: 'diavola',
    name: 'Diavola Pizza',
    description: 'Spicy salami, chilli flakes and mozzarella on a pizza base.',
    image: '/Pizza/Pepperoni%20Pizza%20on%20Black%20Background.png',
    price: 459,
    isVeg: false,
  },
  {
    id: 'pesto-chicken',
    name: 'Pesto Chicken Pizza',
    description: 'Pesto chicken, cherry tomato and mozzarella on a pizza base.',
    image: '/Pizza/Charred%20Pesto%20Chicken%20Pizza.png',
    price: 489,
    isVeg: false,
  },
  {
    id: 'corn-cheese',
    name: 'Corn & Cheese Pizza',
    description: 'Sweet corn, mozzarella and herbs on a pizza base.',
    image: '/Pizza/Loaded%20Jalape%C3%B1o%20Corn%20Garden%20Pizza.png',
    price: 329,
    isVeg: true,
  },
  {
    id: 'mushroom-delight',
    name: 'Mushroom Delight Pizza',
    description: 'Mushroom, onion and extra mozzarella on a pizza base.',
    image: '/Pizza/Mushroom%20and%20Red%20Onion%20Pizza.png',
    price: 359,
    isVeg: true,
  },
]

const beverages: Product[] = [
  {
    id: 'pepsi',
    name: 'Pepsi',
    description: 'Chilled cola to refresh your meal.',
    image: '/Beverages/HD%20Cold%20Pepsi%20Soda%20Can%20Transparent%20PNG.png',
    price: 60,
  },
  {
    id: 'lemonade',
    name: 'Lemonade',
    description: 'Fresh lemon cooler with a tangy twist.',
    image: '/Beverages/Crisp%20Lemonade%20with%20Mint%20and%20Ice.png',
    price: 80,
  },
  {
    id: 'iced-tea',
    name: 'Iced Tea',
    description: 'Chilled lemon iced tea.',
    image: '/Beverages/Chilled%20Lemon%20Mint%20Iced%20Tea.png',
    price: 90,
  },
  {
    id: 'orange-juice',
    name: 'Orange Juice',
    description: 'Freshly squeezed orange juice.',
    image: '/Beverages/Vibrant%20Orange%20Juice%20with%20Fresh%20Garnish.png',
    price: 100,
  },
  {
    id: 'chocolate-shake',
    name: 'Chocolate Shake',
    description: 'Rich and creamy chocolate milkshake.',
    image: '/Beverages/Decadent%20Chocolate%20Freakshake%20Delight.png',
    price: 120,
  },
  {
    id: 'sparkling-water',
    name: 'Sparkling Water',
    description: 'Crisp and refreshing sparkling water.',
    image: '/Beverages/Sparkling%20Lemon%20Mint%20Soda.png',
    price: 70,
  },
]

const vegPizzas = products.filter((product) => product.isVeg);
const nonVegPizzas = products.filter((product) => !product.isVeg);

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
      <section>
        <div className="container py-12">
          <Tabs defaultValue="all">
            <TabsList>
              <TabsTrigger value="all" className="text-md">All</TabsTrigger>
              <TabsTrigger value="veg" className="text-md">Veg</TabsTrigger>
              <TabsTrigger value="non-veg" className="text-md">Non-Veg</TabsTrigger>
              <TabsTrigger value="beverages" className="text-md">Beverages</TabsTrigger>
            </TabsList>
            <TabsContent value="all">
              <div className="grid grid-cols-1 gap-6 mt-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {
                  products.map((product) => (
                    <ProductCard product={product} key={product.id} />
                  ))}
              </div>
            </TabsContent>
            <TabsContent value="veg">
              <div className="grid grid-cols-1 gap-6 mt-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {
                  vegPizzas.map((product) => (
                    <ProductCard product={product} key={product.id} />
                  ))}
              </div>
            </TabsContent>
            <TabsContent value="non-veg">
              <div className="grid grid-cols-1 gap-6 mt-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                {
                  nonVegPizzas.map((product) => (
                    <ProductCard product={product} key={product.id} />
                  ))}
              </div>
            </TabsContent>
            <TabsContent value="beverages">
              <div className="grid grid-cols-1 gap-6 mt-6 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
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
