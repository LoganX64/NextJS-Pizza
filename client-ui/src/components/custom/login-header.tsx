import Link from 'next/link';

import Logo from './logo';

/**
 * Alternate header used only on the login route: a cream ribbon with a curved
 * lower edge and a slim Italian tricolour trim. The header is absolute so the
 * page background can show through the curve.
 */
const LoginHeader = () => {
    return (
        <header className="pointer-events-none absolute inset-x-0 top-0 z-40">
            <div className="relative h-[104px] sm:h-[124px] lg:h-[132px]">
                <svg
                    aria-hidden="true"
                    viewBox="0 0 1536 164"
                    preserveAspectRatio="none"
                    className="absolute inset-x-0 top-0 h-[110px] w-full sm:h-[130px] lg:h-[140px]">
                    <path
                        d="M0 0H1536V116C1300 142 1120 150 900 150C620 150 320 148 0 156Z"
                        fill="#f7f1e3"
                    />
                    <path
                        d="M0 156C320 148 620 150 900 150C1120 150 1300 142 1536 116"
                        fill="none"
                        stroke="#2f7d4f"
                        strokeWidth="3"
                    />
                    <path
                        d="M0 160C320 152 620 154 900 154C1120 154 1300 146 1536 120"
                        fill="none"
                        stroke="#fffdf7"
                        strokeWidth="3"
                    />
                    <path
                        d="M0 164C320 156 620 158 900 158C1120 158 1300 150 1536 124"
                        fill="none"
                        stroke="#b11a12"
                        strokeWidth="3"
                    />
                </svg>

                <div className="container relative z-10 flex h-full items-center gap-3 pointer-events-auto sm:gap-4 lg:gap-5">
                    <Link href="/" aria-label="Pizzaiolo home" className="shrink-0">
                        <Logo priority className="h-16 w-auto sm:h-20 lg:h-[88px]" />
                    </Link>
                    <span aria-hidden="true" className="hidden h-9 w-px bg-foreground/25 sm:block" />
                    <p className="hidden font-display text-[13px] italic leading-[1.15] tracking-tight text-basil sm:block lg:text-sm">
                        Crafted with Passion,
                        <br />
                        Baked with Tradition.
                    </p>
                </div>
            </div>
        </header>
    );
};

export default LoginHeader;
