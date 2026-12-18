import Image from "next/image";

type AccountHeroProps = {
  title: string;
  accent: string;
  subtitle: string;
};

/** Full-width pizza photograph used as the banner for the account pages. */
const AccountHero = ({ title, accent, subtitle }: AccountHeroProps) => (
  <section className="relative isolate w-full overflow-hidden bg-stone-900">
    <div className="relative h-[270px] sm:h-[330px] lg:h-[370px]">
      <Image
        src="/icons/images/scenes/Wood-Fired Pizza Pull.png"
        alt=""
        fill
        priority
        sizes="100vw"
        className="scale-[1.15] translate-x-[6%] object-cover object-[60%_50%]"
      />
      <div
        aria-hidden="true"
        className="absolute inset-0 bg-gradient-to-r from-stone-950/95 via-stone-950/55 to-stone-950/10"
      />
      <div
        aria-hidden="true"
        className="absolute inset-0 bg-gradient-to-t from-stone-950/60 via-transparent to-transparent"
      />
    </div>

    <div className="absolute inset-0 z-10">
      <div className="container flex h-full flex-col justify-end pb-12 sm:pb-16 lg:pl-[256px]">
        <div className="max-w-2xl">
          <h1 className="font-display text-4xl font-normal italic leading-none tracking-tight text-white drop-shadow-md sm:text-5xl lg:text-6xl">
            {title} <span className="font-bold italic text-[#e6b866]">{accent}</span>
          </h1>
          <p className="mt-3 font-display text-base italic text-white/90 sm:mt-4 sm:text-lg">
            {subtitle}
          </p>
          <div
            aria-hidden="true"
            className="mt-3 flex h-[3px] w-36 overflow-hidden rounded-full sm:mt-4 sm:w-44"
          >
            <span className="flex-1 bg-[#2f7d4f]" />
            <span className="flex-1 bg-white" />
            <span className="flex-1 bg-primary" />
          </div>
        </div>
      </div>
    </div>
  </section>
);

export default AccountHero;
