import Link from "next/link";
import { Facebook, Instagram, Youtube } from "lucide-react";

import Logo from "@/components/custom/logo";

const links = [
  { label: "Menu", href: "/#menu" },
  { label: "About Us", href: "/about" },
  { label: "Contact", href: "/contact" },
];

const socials = [
  { label: "Instagram", href: "#", Icon: Instagram },
  { label: "Facebook", href: "#", Icon: Facebook },
  { label: "YouTube", href: "#", Icon: Youtube },
];

/** Slim single-row footer used across the account area. */
const AccountFooter = () => (
  <footer className="relative overflow-hidden bg-basil text-basil-foreground">
    <svg
      aria-hidden="true"
      viewBox="0 0 240 120"
      preserveAspectRatio="none"
      className="pointer-events-none absolute -right-2 top-0 hidden h-full w-[240px] sm:block"
    >
      <path d="M240 -10 C170 18 130 44 70 130" fill="none" stroke="#2f7d4f" strokeWidth="16" />
      <path d="M240 -10 C182 26 146 50 92 130" fill="none" stroke="#fffdf7" strokeWidth="16" />
      <path d="M240 -10 C196 34 162 58 114 130" fill="none" stroke="#b11a12" strokeWidth="16" />
    </svg>

    <div className="container relative z-10 flex flex-col gap-5 py-6 sm:flex-row sm:items-center sm:justify-between sm:gap-6">
      <div className="flex items-center gap-5">
        <div className="inline-flex rounded-xl bg-cream px-3 py-1.5 shadow-sm">
          <Logo className="h-11" />
        </div>
        <span aria-hidden="true" className="hidden h-10 w-px bg-white/25 sm:block" />
        <nav aria-label="Footer" className="flex items-center gap-5">
          {links.map((link) => (
            <Link
              key={link.label}
              href={link.href}
              className="text-sm font-medium text-white/85 transition-colors hover:text-white"
            >
              {link.label}
            </Link>
          ))}
        </nav>
      </div>

      <div className="flex flex-wrap items-center gap-5 sm:pr-24">
        <div className="flex items-center gap-4">
          {socials.map(({ label, href, Icon }) => (
            <Link
              key={label}
              href={href}
              aria-label={label}
              className="text-white/85 transition-colors hover:text-white"
            >
              <Icon className="h-5 w-5" />
            </Link>
          ))}
        </div>
        <span aria-hidden="true" className="hidden h-10 w-px bg-white/25 md:block" />
        <p className="text-xs text-white/85 sm:text-sm">
          &copy; {new Date().getFullYear()} Pizzaiolo. All rights reserved.
        </p>
      </div>
    </div>
  </footer>
);

export default AccountFooter;
