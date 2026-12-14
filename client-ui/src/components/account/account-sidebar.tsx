import Image from "next/image";
import Link from "next/link";
import { LogOut, MapPin, Package, UserRound } from "lucide-react";

import { cn } from "@/lib/utils";

export type ActiveSection = "orders" | "profile" | "address";

const navItems = [
  { label: "My Orders", href: "/orders", icon: Package, key: "orders" },
  { label: "Profile", href: "/profile", icon: UserRound, key: "profile" },
  { label: "Address Book", href: "/profile#address", icon: MapPin, key: "address" },
] as const;

const AccountSidebar = ({ active }: { active: ActiveSection }) => (
  <aside className="relative isolate overflow-hidden rounded-[24px] border border-[#e7d5b5]/80 bg-white shadow-sm">
    <div className="flex flex-col items-center px-5 pb-6 pt-7 text-center">
      <span className="flex h-[76px] w-[76px] items-center justify-center rounded-full bg-primary font-display text-4xl leading-none text-primary-foreground shadow-inner">
        J
      </span>
      <p className="mt-3 text-[15px] font-extrabold text-foreground">Jitin K</p>
      <p className="text-xs text-muted-foreground">you@example.com</p>
    </div>

    <nav className="border-t border-[#e7d5b5]/70 px-3 py-4" aria-label="Account">
      <ul className="space-y-1">
        {navItems.map(({ label, href, icon: Icon, key }) => {
          const isActive = active === key;
          return (
            <li key={label}>
              <Link
                href={href}
                aria-current={isActive ? "page" : undefined}
                className={cn(
                  "flex items-center gap-3 rounded-xl px-4 py-3 text-sm font-semibold transition-colors",
                  isActive
                    ? "bg-primary text-primary-foreground shadow-sm"
                    : "text-foreground hover:bg-primary/10 hover:text-primary"
                )}
              >
                <Icon className="h-[18px] w-[18px]" aria-hidden="true" />
                {label}
              </Link>
            </li>
          );
        })}
        <li>
          <Link
            href="/login"
            className="flex items-center gap-3 rounded-xl px-4 py-3 text-sm font-semibold text-foreground transition-colors hover:bg-primary/10 hover:text-primary"
          >
            <LogOut className="h-[18px] w-[18px]" aria-hidden="true" />
            Logout
          </Link>
        </li>
      </ul>
    </nav>

    <div className="relative h-44 sm:h-48">
      <Image
        src="/Sepia Colosseum Watercolor Sketch-no bg.png"
        alt=""
        fill
        sizes="240px"
        className="object-contain object-bottom opacity-90"
      />
      <div
        aria-hidden="true"
        className="absolute -bottom-6 -left-6 h-24 w-28 overflow-hidden opacity-80 mix-blend-multiply"
      >
        <Image
          src="/Fresh Basil Leaf Sticker Collection.png"
          alt=""
          fill
          sizes="112px"
          className="object-cover object-left-top"
        />
      </div>
    </div>
  </aside>
);

export default AccountSidebar;
