import Image from "next/image";
import Link from "next/link";
import { ArrowRight } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

type PromoBannerProps = {
  /** Script-styled opening of the headline. */
  title?: string;
  /** Optional serif italic ending of the headline. */
  accentTitle?: string;
  subtitle?: string;
  className?: string;
};

const PromoBanner = ({
  title = "Craving more pizza?",
  accentTitle,
  subtitle = "Order again and enjoy the taste!",
  className,
}: PromoBannerProps) => (
  <section
    className={cn(
      "relative isolate overflow-hidden rounded-[22px] border border-basil/30 bg-gradient-to-r from-[#123b1f] via-[#1d5a2d] to-[#123b1f] px-6 py-7 shadow-sm sm:px-8",
      className ?? "mt-4"
    )}
  >
    <div aria-hidden="true" className="absolute inset-0">
      <div className="absolute -left-4 bottom-0 h-[120%] w-[40%] opacity-60 [mask-image:linear-gradient(to_right,black_45%,transparent)] sm:w-[30%] sm:opacity-90">
        <Image
          src="/icons/images/scenes/Rustic Tomatoes, Basil, and Olive Oil.png"
          alt=""
          fill
          sizes="(max-width: 640px) 40vw, 420px"
          className="object-cover object-left-bottom"
        />
      </div>
      <div className="absolute -right-4 top-0 h-full w-[46%] opacity-70 [mask-image:linear-gradient(to_left,black_50%,transparent)] sm:w-[38%] sm:opacity-95">
        <Image
          src="/icons/images/scenes/Rustic Wood-Fired Pizza Feast.png"
          alt=""
          fill
          sizes="(max-width: 640px) 46vw, 520px"
          className="object-cover object-[62%_center]"
        />
      </div>
      <div className="absolute inset-0 bg-[#123b1f]/55 sm:bg-transparent" />
    </div>

    <div className="relative z-10 flex flex-col items-start gap-4 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:pl-[26%] sm:pr-[23%]">
      <div className="origin-left -rotate-3">
        <p className="font-script text-3xl leading-[1.1] text-amber-300 sm:text-4xl sm:leading-none">
          <span className="block whitespace-nowrap sm:inline">{title}</span>{" "}
          {accentTitle ? (
            <span className="block whitespace-nowrap font-display font-bold italic tracking-tight sm:inline">
              {accentTitle}
            </span>
          ) : null}
        </p>
        <p className="mt-1 font-display text-sm italic text-white/90 sm:text-base">
          {subtitle}
        </p>
      </div>
      <Button
        asChild
        className="h-auto shrink-0 rounded-full bg-primary px-6 py-2.5 text-sm font-bold text-primary-foreground shadow-md hover:bg-primary/90"
      >
        <Link href="/#menu">
          Order Now
          <ArrowRight className="h-4 w-4" aria-hidden="true" />
        </Link>
      </Button>
    </div>
  </section>
);

export default PromoBanner;
