const LoginHero = () => {
    return (
        <div className="max-w-2xl text-center lg:mt-20 lg:text-left xl:mt-28">
            <h1 className="font-display text-[clamp(2.75rem,6.5vw,5.5rem)] font-bold italic leading-[0.95] tracking-tight text-[#fdf6e6] [text-shadow:0_6px_28px_rgba(0,0,0,0.55)]">
                Welcome{' '}
                <span className="relative inline-block pb-4">
                    <span className="text-[#f4c542]">Back!</span>
                    <svg
                        aria-hidden="true"
                        viewBox="0 0 380 30"
                        fill="none"
                        preserveAspectRatio="none"
                        className="absolute bottom-0 left-0 h-4 w-full -rotate-1 sm:h-5">
                        <path d="M4 10C100 1 260 2 374 8" stroke="#2f7d4f" strokeWidth="7" strokeLinecap="round" />
                        <path d="M4 17C100 8 260 9 374 15" stroke="#fffdf7" strokeWidth="7" strokeLinecap="round" />
                        <path d="M4 24C100 15 260 16 374 22" stroke="#b11a12" strokeWidth="7" strokeLinecap="round" />
                    </svg>
                </span>
            </h1>

            <p className="mx-auto mt-5 max-w-lg text-base font-medium leading-relaxed text-[#fdf6e6] [text-shadow:0_2px_16px_rgba(0,0,0,0.65)] sm:text-lg lg:mx-0 lg:text-[1.55rem] lg:leading-snug">
                Log in to your Pizzaiolo account and continue your delicious journey.
            </p>
        </div>
    );
};

export default LoginHero;
