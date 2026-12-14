import type { Metadata } from "next";
import { Mail, MapPin, Pencil, Phone, UserRound } from "lucide-react";

import AccountShell from "@/components/account/account-shell";
import { Button } from "@/components/ui/button";

export const metadata: Metadata = {
  title: "My Profile",
  description: "Manage your Pizzaiolo account details and saved addresses.",
};

const fields = [
  { label: "Full Name", value: "Jitin K", icon: UserRound },
  { label: "Email Address", value: "you@example.com", icon: Mail },
  { label: "Phone Number", value: "+91 98000 98998", icon: Phone },
];

const ProfilePage = () => (
  <AccountShell
    active="profile"
    title="My"
    accent="Profile"
    subtitle="Manage your account details and saved addresses."
  >
    <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-2xl font-bold italic text-foreground sm:text-3xl">
          Personal Information
        </h2>
        <Button
          variant="outline"
          size="sm"
          className="h-auto rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5"
        >
          <Pencil className="h-4 w-4" aria-hidden="true" />
          Edit Profile
        </Button>
      </div>

      <div className="mt-5 flex items-center gap-4 border-b border-[#e7d5b5]/70 pb-5">
        <span className="flex h-16 w-16 shrink-0 items-center justify-center rounded-full bg-primary font-display text-3xl text-primary-foreground">
          J
        </span>
        <div>
          <p className="text-lg font-extrabold text-foreground">Jitin K</p>
          <p className="text-sm text-muted-foreground">you@example.com</p>
        </div>
      </div>

      <dl className="mt-5 grid gap-4 sm:grid-cols-2">
        {fields.map(({ label, value, icon: Icon }) => (
          <div
            key={label}
            className="flex items-center gap-3 rounded-xl border border-[#e7d5b5]/70 bg-cream/60 px-4 py-3"
          >
            <Icon className="h-5 w-5 shrink-0 text-basil" aria-hidden="true" />
            <div className="min-w-0">
              <dt className="text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
                {label}
              </dt>
              <dd className="truncate text-sm font-bold text-foreground">{value}</dd>
            </div>
          </div>
        ))}
      </dl>
    </section>

    <section
      id="address"
      className="mt-6 scroll-mt-28 rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="font-display text-2xl font-bold italic text-foreground sm:text-3xl">
          Saved Addresses
        </h2>
        <span className="rounded-full bg-[#e6f3e2] px-3 py-1 text-xs font-extrabold text-basil">
          Default
        </span>
      </div>
      <div className="mt-5 flex items-start gap-3 rounded-xl border border-[#e7d5b5]/70 bg-cream/60 p-4">
        <MapPin className="mt-0.5 h-5 w-5 shrink-0 text-primary" aria-hidden="true" />
        <div>
          <p className="text-sm font-extrabold text-foreground">Home</p>
          <p className="mt-1 text-sm leading-relaxed text-muted-foreground">
            12 Slice Street, Sector 21
            <br />
            New Delhi, Delhi 110001
          </p>
        </div>
      </div>
    </section>
  </AccountShell>
);

export default ProfilePage;
