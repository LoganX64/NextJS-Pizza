import { Briefcase, Home, MapPin, Pencil, Plus, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";

const addresses = [
  {
    id: "home",
    title: null,
    lines: ["12 Silco Street, Sector 21,", "New Delhi 110001"],
    isDefault: true,
    icon: Home,
  },
  {
    id: "office",
    title: "Office Address",
    lines: ["BKC, Mumbai 400051"],
    isDefault: false,
    icon: Briefcase,
  },
];

/** Delivery address list with add, edit and remove actions. */
const DeliveryAddresses = () => (
  <section
    id="address"
    className="h-full scroll-mt-28 rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6"
  >
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex items-center gap-3">
        <MapPin
          className="h-5 w-5 text-basil sm:h-6 sm:w-6 [&>circle]:fill-white [&>path]:fill-basil"
          aria-hidden="true"
        />
        <h2 className="font-display text-lg font-bold text-foreground sm:text-xl">
          Delivery Addresses
        </h2>
      </div>
      <Button
        variant="outline"
        size="sm"
        className="h-auto rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5"
      >
        <Plus className="h-4 w-4" aria-hidden="true" />
        Add New Address
      </Button>
    </div>

    <ul className="mt-3 divide-y divide-[#e7d5b5]/70">
      {addresses.map(({ id, title, lines, isDefault, icon: Icon }) => (
        <li key={id} className="flex items-start gap-3 py-4 last:pb-1">
          <Icon
            className="mt-0.5 h-5 w-5 shrink-0 text-foreground/80"
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1 text-sm">
            {title ? <p className="font-bold text-foreground">{title}</p> : null}
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-muted-foreground">
              <p className="leading-relaxed">{lines[0]}</p>
              {isDefault ? (
                <span className="rounded-full bg-[#e6f3e2] px-2.5 py-0.5 text-[11px] font-extrabold text-basil">
                  Default
                </span>
              ) : null}
            </div>
            {lines.slice(1).map((line) => (
              <p key={line} className="leading-relaxed text-muted-foreground">
                {line}
              </p>
            ))}
          </div>

          <div className="flex shrink-0 items-center gap-1">
            <button
              type="button"
              aria-label={`Edit ${title ?? "address"}`}
              className="flex h-8 w-8 items-center justify-center rounded-full text-foreground/70 transition-colors hover:bg-primary/10 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Pencil className="h-4 w-4" aria-hidden="true" />
            </button>
            <button
              type="button"
              aria-label={`Delete ${title ?? "address"}`}
              className="flex h-8 w-8 items-center justify-center rounded-full text-primary transition-colors hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Trash2 className="h-4 w-4" aria-hidden="true" />
            </button>
          </div>
        </li>
      ))}
    </ul>
  </section>
);

export default DeliveryAddresses;
