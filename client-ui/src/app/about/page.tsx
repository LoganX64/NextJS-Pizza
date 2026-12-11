import type { Metadata } from 'next';
import Link from 'next/link';

import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import Logo from '@/components/custom/logo';

export const metadata: Metadata = {
    title: 'About Us',
    description:
        'At Pizzaiolo, we bring the love of Italian pizza-making to the heart of Delhi. Crafted with Passion, Baked with Tradition.',
};

export default function AboutPage() {
    return (
        <>
            <section className="border-b border-border bg-cream/65 py-12 sm:py-16">
                <div className="container">
                    <div className="mx-auto max-w-3xl text-center">
                        <p className="text-xs font-bold uppercase tracking-[0.16em] text-basil sm:text-sm">
                            Our Story
                        </p>
                        <h1 className="mt-3 text-3xl font-black tracking-tight text-foreground sm:text-4xl lg:text-5xl">
                            About Pizzaiolo
                        </h1>
                        <p className="mt-3 text-base text-muted-foreground sm:text-lg">
                            Italian heritage meets modern pizzeria in the heart of Delhi.
                        </p>
                    </div>
                </div>
            </section>

            <section className="bg-white py-12 sm:py-16">
                <div className="container">
                    <div className="mx-auto grid max-w-5xl grid-cols-1 items-center gap-8 lg:grid-cols-[1.25fr_0.75fr] lg:gap-12">
                        <Card className="rounded-2xl border border-border bg-background/60 p-6 shadow-sm sm:p-9">
                            <div className="space-y-4 text-base leading-relaxed text-foreground/90 sm:text-lg">
                                <p>
                                    At Pizzaiolo, we bring the love of Italian pizza-making to the heart of Delhi.
                                    Inspired by the rich traditions of Naples and crafted for today&apos;s food lovers,
                                    we believe every pizza deserves great ingredients, fresh flavours, and a whole lot
                                    of passion.
                                </p>
                                <p>
                                    From perfectly prepared dough to delicious toppings and freshly baked crusts, every
                                    slice is made to bring people together.
                                </p>
                                <p>
                                    Whether you&apos;re enjoying a meal with friends, spending time with family, or
                                    simply satisfying your pizza cravings, Pizzaiolo is here to make every bite special.
                                </p>
                                <p className="pt-2 font-black tracking-tight text-primary">
                                    Crafted with Passion, Baked with Tradition.
                                </p>
                            </div>

                            <div className="mt-8 flex flex-wrap items-center gap-3">
                                <Button asChild size="lg" className="rounded-full px-7 font-bold">
                                    <Link href="/#menu">Explore the menu</Link>
                                </Button>
                                <Button
                                    asChild
                                    variant="outline"
                                    size="lg"
                                    className="rounded-full px-6 font-semibold"
                                >
                                    <Link href="/contact">Contact us</Link>
                                </Button>
                            </div>
                        </Card>

                        <div className="flex flex-col items-center justify-center rounded-2xl border border-border bg-cream/70 p-8 text-center shadow-sm">
                            <Logo className="h-32 w-auto sm:h-40" />
                            <div className="mt-6 grid w-full grid-cols-2 gap-3 border-t border-border pt-6 text-left">
                                <div className="rounded-xl bg-white p-3.5 shadow-sm">
                                    <p className="text-xl font-black text-primary">45 min</p>
                                    <p className="mt-0.5 text-xs font-medium text-muted-foreground">
                                        Hot delivery guarantee
                                    </p>
                                </div>
                                <div className="rounded-xl bg-white p-3.5 shadow-sm">
                                    <p className="text-xl font-black text-basil">100%</p>
                                    <p className="mt-0.5 text-xs font-medium text-muted-foreground">
                                        Freshly baked dough
                                    </p>
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </section>
        </>
    );
}
