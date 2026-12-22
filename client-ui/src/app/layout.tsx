import type { Metadata } from "next";
import { Manrope, Playfair_Display } from "next/font/google";
import { Analytics } from "@vercel/analytics/next";
import "./globals.css";
import { cn } from "@/lib/utils";
import {
  getSiteUrl,
  SITE_DESCRIPTION,
  SITE_NAME,
  SITE_TITLE,
} from "@/lib/site";
import Header from "@/components/custom/header";
import { ConditionalFooter } from "@/components/custom/conditional-footer";
import { HideOnLogin } from "@/components/custom/hide-on-login";
import { MobileBottomNav } from "@/components/custom/mobile-bottom-nav";
import { SessionProvider } from "@/components/providers/session-provider";
import { CartProvider } from "@/components/providers/cart-provider";
import { SiteConfigProvider } from "@/components/providers/site-config-provider";

const manrope = Manrope({ subsets: ['latin'], variable: "--font-manrope" });
const playfair = Playfair_Display({
  subsets: ['latin'],
  variable: "--font-playfair",
  style: ['normal', 'italic'],
});

export const metadata: Metadata = {
  metadataBase: new URL(getSiteUrl()),
  title: {
    default: SITE_TITLE,
    template: `%s | ${SITE_NAME}`,
  },
  description: SITE_DESCRIPTION,
  applicationName: SITE_NAME,
  keywords: [
    "Pizzaiolo",
    "Italian pizza",
    "wood-fired pizza",
    "pizza delivery",
    "order pizza online",
    "custom pizza",
    "veg pizza",
    "non-veg pizza",
    "beverages",
  ],
  authors: [{ name: SITE_NAME }],
  creator: SITE_NAME,
  alternates: {
    canonical: "/",
  },
  openGraph: {
    type: "website",
    locale: "en_IN",
    url: "/",
    siteName: SITE_NAME,
    title: SITE_TITLE,
    description: SITE_DESCRIPTION,
    images: [
      {
        url: "/icons/brand/og-image.png",
        width: 1200,
        height: 630,
        alt: "Pizzaiolo - Crafted with Passion, Baked with Tradition.",
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: SITE_TITLE,
    description: SITE_DESCRIPTION,
    images: ["/icons/brand/og-image.png"],
  },
  robots: {
    index: true,
    follow: true,
    googleBot: {
      index: true,
      follow: true,
      "max-image-preview": "large",
      "max-snippet": -1,
    },
  },
  icons: {
    icon: [
      { url: "/icons/brand/icon.png", sizes: "64x64", type: "image/png" },
    ],
    apple: [{ url: "/icons/brand/apple-icon.png", sizes: "180x180", type: "image/png" }],
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      <body
        className={cn(
          "min-h-screen bg-background font-manrope antialiased flex flex-col",
          manrope.variable,
          playfair.variable
        )}
      >
        <SessionProvider>
          <SiteConfigProvider>
            <CartProvider>
              <Header />
              <main className="flex-1">
                {children}
              </main>
              <HideOnLogin>
                <ConditionalFooter />
                <MobileBottomNav />
              </HideOnLogin>
            </CartProvider>
          </SiteConfigProvider>
        </SessionProvider>
        <Analytics />

      </body>
    </html>
  );
}
