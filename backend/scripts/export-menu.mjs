#!/usr/bin/env node
// Exports the deployed frontend catalog (client-ui/src/data/menu.ts) plus the
// static restaurant/menu configuration into backend/seeds/catalog.json.
//
// Usage (Node 22, from the repository root or backend/):
//   node backend/scripts/export-menu.mjs
//
// The generated JSON is committed and read by `cmd/seed` (D22).

import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const backendDir = path.resolve(scriptDir, '..');
const repoRoot = path.resolve(backendDir, '..');
const menuPath = path.join(repoRoot, 'client-ui', 'src', 'data', 'menu.ts');
const outPath = path.join(backendDir, 'seeds', 'catalog.json');

if (!existsSync(menuPath)) {
    throw new Error(`menu.ts not found at ${menuPath}`);
}

const menu = await import(pathToFileURL(menuPath).href);
const pizzas = menu.products ?? [];
const beverages = menu.beverages ?? [];
const desserts = menu.desserts ?? [];

const POPULAR = [
    { slug: 'margherita', rank: 1, tag: 'Bestseller' },
    { slug: 'pepperoni', rank: 2, tag: 'Bestseller' },
    { slug: 'farmhouse', rank: 3, tag: 'Veg favourite' },
    { slug: 'four-cheese', rank: 4, tag: "Chef's pick" },
    { slug: 'bbq-chicken', rank: 5, tag: 'Smoky favourite' },
    { slug: 'paneer-tikka', rank: 6, tag: "Chef's pick" },
];

const RECOMMENDATIONS = [
    'veggie-supreme',
    'bbq-chicken',
    'four-cheese',
    'hawaiian',
    'farmhouse',
    'mexican-fiesta',
];

const popularBySlug = new Map(POPULAR.map((item) => [item.slug, item]));

function toProduct(item, categoryType, sortOrder) {
    const popular = popularBySlug.get(item.id);
    const recommendationRank = RECOMMENDATIONS.indexOf(item.id);
    return {
        slug: item.id,
        name: item.name,
        description: item.description,
        imageUrl: item.image,
        categoryType,
        basePricePaise: item.price * 100,
        isVeg: typeof item.isVeg === 'boolean' ? item.isVeg : null,
        shape: categoryType === 'pizza' ? item.shape ?? 'round' : null,
        isAvailable: true,
        isPopular: Boolean(popular),
        popularRank: popular ? popular.rank : null,
        popularTag: popular ? popular.tag : null,
        isRecommended: recommendationRank >= 0,
        recommendationRank: recommendationRank >= 0 ? recommendationRank + 1 : null,
        sortOrder,
    };
}

const products = [
    ...pizzas.map((item, index) => toProduct(item, 'pizza', index)),
    ...beverages.map((item, index) => toProduct(item, 'beverage', pizzas.length + index)),
    ...desserts.map((item, index) => toProduct(item, 'dessert', pizzas.length + beverages.length + index)),
];

const categories = [
    {
        slug: 'all',
        name: 'All',
        imageUrl: '/icons/category/all.png',
        sortOrder: 0,
        kind: 'dynamic',
        productSlugs: [],
    },
    {
        slug: 'classic',
        name: 'Classic',
        imageUrl: '/icons/category/classic.png',
        sortOrder: 1,
        kind: 'curated',
        productSlugs: ['margherita', 'pepperoni', 'farmhouse', 'four-cheese', 'hawaiian', 'sicilian'],
    },
    {
        slug: 'veg',
        name: 'Veg Pizza',
        imageUrl: '/icons/category/veg.png',
        sortOrder: 2,
        kind: 'dynamic',
        productSlugs: [],
    },
    {
        slug: 'non-veg',
        name: 'Non-Veg',
        imageUrl: '/icons/category/non-veg.png',
        sortOrder: 3,
        kind: 'dynamic',
        productSlugs: [],
    },
    {
        slug: 'special',
        name: 'Special',
        imageUrl: '/icons/category/special.png',
        sortOrder: 4,
        kind: 'curated',
        productSlugs: [
            'margherita',
            'pepperoni',
            'bbq-chicken',
            'paneer-tikka',
            'veggie-supreme',
            'pesto-chicken',
        ],
    },
    {
        slug: 'beverages',
        name: 'Beverages',
        imageUrl: '/icons/orange-juice.png',
        sortOrder: 5,
        kind: 'dynamic',
        productSlugs: [],
    },
    {
        slug: 'desserts',
        name: 'Desserts',
        imageUrl: '/icons/cheesecake.png',
        sortOrder: 6,
        kind: 'dynamic',
        productSlugs: [],
    },
];

const catalog = {
    source: 'client-ui/src/data/menu.ts',
    restaurant: {
        slug: 'pizzaiolo-new-delhi',
        name: 'Pizzaiolo',
        tagline: 'Crafted with Passion, Baked with Tradition.',
        description:
            'Italian heritage meets modern pizzeria. Wood-fired pizzas crafted with passion and delivered fresh in 45 minutes.',
        phone: '+91 9800 098 998',
        email: 'hello@pizzaiolo.com',
        addressLine1: '12 Silco Street, Sector 21',
        city: 'New Delhi',
        state: 'New Delhi',
        postalCode: '110001',
        country: 'IN',
        currency: 'INR',
        timezone: 'Asia/Kolkata',
        deliveryFeePaise: 4900,
        freeDeliveryThresholdPaise: 49900,
        minOrderPaise: 0,
        estimatedDeliveryMinutes: 45,
        isAcceptingOrders: true,
        taxInclusive: true,
        socialLinks: {
            instagram: '#',
            facebook: '#',
            youtube: '#',
        },
    },
    openingHours: [
        { dayOfWeek: 0, isClosed: false, opensAt: '12:00', closesAt: '22:00' },
        { dayOfWeek: 1, isClosed: false, opensAt: '11:00', closesAt: '23:00' },
        { dayOfWeek: 2, isClosed: false, opensAt: '11:00', closesAt: '23:00' },
        { dayOfWeek: 3, isClosed: false, opensAt: '11:00', closesAt: '23:00' },
        { dayOfWeek: 4, isClosed: false, opensAt: '11:00', closesAt: '23:00' },
        { dayOfWeek: 5, isClosed: false, opensAt: '11:00', closesAt: '00:00' },
        { dayOfWeek: 6, isClosed: false, opensAt: '11:00', closesAt: '00:00' },
    ],
    sizes: [
        { slug: 'small', label: 'Small', priceDeltaPaise: 0, sortOrder: 0 },
        { slug: 'medium', label: 'Medium', priceDeltaPaise: 10000, sortOrder: 1 },
        { slug: 'large', label: 'Large', priceDeltaPaise: 20000, sortOrder: 2 },
    ],
    crusts: [
        { slug: 'thin', label: 'Thin', priceDeltaPaise: 0, sortOrder: 0 },
        { slug: 'thick', label: 'Thick', priceDeltaPaise: 5000, sortOrder: 1 },
    ],
    toppings: [
        {
            slug: 'chicken',
            legacyId: '1',
            name: 'Chicken',
            imageUrl: '/icons/images/menu/toppings/chicken.png',
            pricePaise: 5000,
            isVeg: false,
            sortOrder: 0,
        },
        {
            slug: 'jalapeno',
            legacyId: '2',
            name: 'Jalapeño',
            imageUrl: '/icons/images/menu/toppings/jelapeno.png',
            pricePaise: 5000,
            isVeg: true,
            sortOrder: 1,
        },
        {
            slug: 'cheese',
            legacyId: '3',
            name: 'Cheese',
            imageUrl: '/icons/images/menu/toppings/cheese.png',
            pricePaise: 5000,
            isVeg: true,
            sortOrder: 2,
        },
    ],
    categories,
    products,
};

mkdirSync(path.dirname(outPath), { recursive: true });
writeFileSync(outPath, `${JSON.stringify(catalog, null, 2)}\n`, 'utf8');
console.log(
    `Wrote ${path.relative(repoRoot, outPath)} (${products.length} products, ` +
        `${categories.length} categories, ${catalog.toppings.length} toppings)`,
);
