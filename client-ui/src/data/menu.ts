export type Product = {
    id: string;
    name: string;
    description: string;
    image: string;
    price: number;
    isVeg?: boolean;
    shape?: 'round' | 'square';
};

export const products: Product[] = [
    {
        id: 'margherita',
        name: 'Margherita Pizza',
        description: 'Tomato, mozzarella and basil on a pizza base.',
        image: '/icons/images/menu/pizza/Isolated%20Margherita%20Pizza%20Delight.png',
        price: 299,
        isVeg: true,
    },
    {
        id: 'pepperoni',
        name: 'Pepperoni Pizza',
        description: 'Spicy pepperoni, mozzarella and herbs on a pizza base.',
        image: '/icons/images/menu/pizza/Classic%20Pepperoni%20Pizza%20Cutout.png',
        price: 399,
        isVeg: false,
    },
    {
        id: 'farmhouse',
        name: 'Farmhouse Pizza',
        description: 'Onion, capsicum, tomato and mushroom on a pizza base.',
        image: '/icons/images/menu/pizza/Loaded%20Farmhouse%20Veggie%20Pizza%20Cutout.png',
        price: 349,
        isVeg: true,
    },
    {
        id: 'veggie-supreme',
        name: 'Veggie Supreme Pizza',
        description: 'Garden vegetables and cheese on a pizza base.',
        image: '/icons/images/menu/pizza/Veggie%20Supreme%20Pizza%20Cutout.png',
        price: 379,
        isVeg: true,
    },
    {
        id: 'bbq-chicken',
        name: 'BBQ Chicken Pizza',
        description: 'Smoky BBQ chicken, onion and mozzarella on a pizza base.',
        image: '/icons/images/menu/pizza/BBQ%20Chicken%20Pizza%20Cutout.png',
        price: 449,
        isVeg: false,
    },
    {
        id: 'chicken-tikka',
        name: 'Chicken Tikka Pizza',
        description: 'Tandoori chicken, onion and capsicum on a pizza base.',
        image: '/icons/images/menu/pizza/Tandoori%20Chicken%20Pizza%20Cutout.png',
        price: 459,
        isVeg: false,
    },
    {
        id: 'paneer-tikka',
        name: 'Paneer Tikka Pizza',
        description: 'Marinated paneer, capsicum and onion on a pizza base.',
        image: '/icons/images/menu/pizza/Tandoori%20Paneer%20Pizza%20Cutout.png',
        price: 429,
        isVeg: true,
    },
    {
        id: 'four-cheese',
        name: 'Four Cheese Pizza',
        description: 'Mozzarella, cheddar, parmesan and blue cheese on a pizza base.',
        image: '/icons/images/menu/pizza/Gourmet%20Four-Cheese%20Pizza%20Cutout.png',
        price: 499,
        isVeg: true,
    },
    {
        id: 'hawaiian',
        name: 'Hawaiian Pizza',
        description: 'Ham, pineapple and mozzarella on a pizza base.',
        image: '/icons/images/menu/pizza/Hawaiian%20Pizza%20on%20Transparent%20Background.png',
        price: 399,
        isVeg: false,
    },
    {
        id: 'mexican-fiesta',
        name: 'Mexican Fiesta Pizza',
        description: 'Jalapeno, corn, onion and capsicum on a pizza base.',
        image: '/icons/images/menu/pizza/Mexican%20Fiesta%20Pizza%20Cutout.png',
        price: 419,
        isVeg: true,
    },
    {
        id: 'sicilian',
        name: 'Sicilian Pizza',
        description: 'Thick crust pizza with tomato, cheese and herbs.',
        image: '/icons/images/menu/pizza/Sicilian%20Pizza%20with%20Roasted%20Tomatoes.png',
        price: 369,
        isVeg: true,
        shape: 'square',
    },
    {
        id: 'marinara',
        name: 'Marinara Pizza',
        description: 'Tomato, garlic, oregano and olive oil on a pizza base.',
        image: '/icons/images/menu/pizza/Charred%20Garlic%20Marinara%20Pizza.png',
        price: 279,
        isVeg: true,
    },
    {
        id: 'diavola',
        name: 'Diavola Pizza',
        description: 'Spicy salami, chilli flakes and mozzarella on a pizza base.',
        image: '/icons/images/menu/pizza/Pepperoni%20Pizza%20on%20Black%20Background.png',
        price: 459,
        isVeg: false,
    },
    {
        id: 'pesto-chicken',
        name: 'Pesto Chicken Pizza',
        description: 'Pesto chicken, cherry tomato and mozzarella on a pizza base.',
        image: '/icons/images/menu/pizza/Charred%20Pesto%20Chicken%20Pizza.png',
        price: 489,
        isVeg: false,
    },
    {
        id: 'corn-cheese',
        name: 'Corn & Cheese Pizza',
        description: 'Sweet corn, mozzarella and herbs on a pizza base.',
        image: '/icons/images/menu/pizza/Loaded%20Jalape%C3%B1o%20Corn%20Garden%20Pizza.png',
        price: 329,
        isVeg: true,
    },
    {
        id: 'mushroom-delight',
        name: 'Mushroom Delight Pizza',
        description: 'Mushroom, onion and extra mozzarella on a pizza base.',
        image: '/icons/images/menu/pizza/Mushroom%20and%20Red%20Onion%20Pizza.png',
        price: 359,
        isVeg: true,
    },
];

export const beverages: Product[] = [
    {
        id: 'pepsi',
        name: 'Pepsi',
        description: 'Chilled cola to refresh your meal.',
        image: '/icons/images/menu/beverages/HD%20Cold%20Pepsi%20Soda%20Can%20Transparent%20PNG.png',
        price: 60,
    },
    {
        id: 'lemonade',
        name: 'Lemonade',
        description: 'Fresh lemon cooler with a tangy twist.',
        image: '/icons/images/menu/beverages/Crisp%20Lemonade%20with%20Mint%20and%20Ice.png',
        price: 80,
    },
    {
        id: 'iced-tea',
        name: 'Iced Tea',
        description: 'Chilled lemon iced tea.',
        image: '/icons/images/menu/beverages/Chilled%20Lemon%20Mint%20Iced%20Tea.png',
        price: 90,
    },
    {
        id: 'orange-juice',
        name: 'Orange Juice',
        description: 'Freshly squeezed orange juice.',
        image: '/icons/images/menu/beverages/Vibrant%20Orange%20Juice%20with%20Fresh%20Garnish.png',
        price: 100,
    },
    {
        id: 'chocolate-shake',
        name: 'Chocolate Shake',
        description: 'Rich and creamy chocolate milkshake.',
        image: '/icons/images/menu/beverages/Decadent%20Chocolate%20Freakshake%20Delight.png',
        price: 120,
    },
    {
        id: 'sparkling-water',
        name: 'Sparkling Water',
        description: 'Crisp and refreshing sparkling water.',
        image: '/icons/images/menu/beverages/Sparkling%20Lemon%20Mint%20Soda.png',
        price: 70,
    },
];

export const desserts: Product[] = [
    {
        id: 'chocolate-sundae',
        name: 'Chocolate Sundae',
        description: 'Chocolate ice cream, whipped cream, cherry and wafer rolls.',
        image: '/icons/images/menu/desserts/Chocolate%20Sundae%20with%20Cherry%20and%20Wafers.png',
        price: 149,
        isVeg: true,
    },
    {
        id: 'chocolate-lava-cake',
        name: 'Chocolate Lava Cake',
        description: 'Warm chocolate cake with a molten centre and fresh strawberry.',
        image: '/icons/images/menu/desserts/Chocolate-lava-caek.png',
        price: 169,
        isVeg: true,
    },
    {
        id: 'fruit-tart',
        name: 'Glazed Fruit Tart',
        description: 'Buttery tart shell filled with custard and glazed fresh fruit.',
        image: '/icons/images/menu/desserts/Glossy%20Glazed%20Fruit%20Tart.png',
        price: 179,
        isVeg: true,
    },
    {
        id: 'strawberry-cheesecake',
        name: 'Strawberry Cheesecake Slice',
        description: 'Creamy cheesecake slice topped with strawberries and fresh mint.',
        image: '/icons/images/menu/desserts/Strawberry%20Cheesecake%20Slice%20with%20Mint.png',
        price: 199,
        isVeg: true,
    },
];

const productsById = new Map(
    [...products, ...beverages, ...desserts].map((product) => [product.id, product])
);

/** Looks up a menu item (pizza, beverage or dessert) by its id. */
export const getProductById = (id: string): Product | undefined => productsById.get(id);
