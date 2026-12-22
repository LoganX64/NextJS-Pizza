'use client';

import Link from "next/link";
import { Facebook, Instagram, Youtube } from "lucide-react";

import Logo from "@/components/custom/logo";
import { useSiteConfig } from "@/components/providers/site-config-provider";

const links = [
  { label: "Menu", href: "/#menu" },
  { label: "About Us", href: "/about" },
  { label: "Contact", href: "/contact" },
];

const socialDefinitions = [
  { key: "instagram", label: "Instagram", Icon: Instagram },
  { key: "facebook", label: "Facebook", Icon: Facebook },
  { key: "youtube", label: "YouTube", Icon: Youtube },
];

/** Slim single-row footer used across the site. */
const AccountFooter = () => {
  const { config } = useSiteConfig();
  const restaurantName = config.restaurant.name || "Pizzaiolo";
  const socialLinks = config.socialLinks ?? {};
  const socials = socialDefinitions
    .map(({ key, label, Icon }) => ({ label, href: socialLinks[key], Icon }))
    .filter((social): social is { label: string; href: string; Icon: typeof Instagram } =>
      Boolean(social.href)
    );

  return (
    <footer className="relative overflow-hidden bg-[#1b3b24] pb-16 text-basil-foreground md:pb-0">
      <svg
        aria-hidden="true"
        viewBox="0 0 220 110"
        preserveAspectRatio="none"
        className="pointer-events-none absolute right-0 top-0 hidden h-full w-[220px] sm:block"
      >
        <path d="M220 -8 C175 42 132 80 76 118" fill="none" stroke="#2f7d4f" strokeWidth="14" />
        <path d="M220 8 C180 54 142 88 94 118" fill="none" stroke="#fffdf7" strokeWidth="14" />
        <path d="M220 24 C185 66 152 96 112 118" fill="none" stroke="#b11a12" strokeWidth="14" />
      </svg>

      <div className="container relative z-10 flex flex-col gap-5 py-4 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:pr-28">
        <div className="flex items-center gap-6 lg:gap-8">
          <Link href="/" aria-label={`${restaurantName} home`} className="shrink-0">
            <Logo className="h-12 w-auto sm:h-14" />
          </Link>
          <span aria-hidden="true" className="hidden h-10 w-px bg-white/25 sm:block" />
          <nav aria-label="Footer" className="flex items-center gap-6 lg:gap-8">
            {links.map((link) => (
              <Link
                key={link.label}
                href={link.href}
                className="text-sm font-medium text-white/90 transition-colors hover:text-white"
              >
                {link.label}
              </Link>
            ))}
          </nav>
        </div>

        <span aria-hidden="true" className="hidden h-10 w-px bg-white/25 md:block" />

        <div className="flex items-center gap-6">
          {socials.map(({ label, href, Icon }) => (
            <Link
              key={label}
              href={href}
              aria-label={label}
              className="text-white/90 transition-colors hover:text-white"
              {...(href.startsWith("http") ? { target: "_blank", rel: "noreferrer" } : {})}
            >
              <Icon className="h-5 w-5" />
            </Link>
          ))}
        </div>

        <span aria-hidden="true" className="hidden h-10 w-px bg-white/25 md:block" />

        <p className="text-xs text-white/90 sm:text-sm">
          &copy; {new Date().getFullYear()} {restaurantName}. All rights reserved.
        </p>
      </div>
    </footer>
  );
};

export default AccountFooter;
