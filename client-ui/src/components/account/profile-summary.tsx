import { CheckCircle2, Pencil, UserRound } from "lucide-react";

import { Button } from "@/components/ui/button";

/** Personal information card shown at the top of the profile dashboard. */
const ProfileSummary = () => (
  <section className="rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div className="flex items-center gap-3">
        <UserRound
          className="h-5 w-5 fill-basil text-basil sm:h-6 sm:w-6"
          aria-hidden="true"
        />
        <h2 className="font-display text-lg font-bold text-foreground sm:text-xl">
          Personal Information
        </h2>
      </div>
      <Button
        variant="outline"
        size="sm"
        className="h-auto rounded-full border-[#e7d5b5] bg-white px-4 py-2 text-xs font-semibold text-foreground shadow-sm hover:bg-[#faf5ec] hover:text-foreground"
      >
        <Pencil className="h-4 w-4" aria-hidden="true" />
        Edit Profile
      </Button>
    </div>

    <div className="mt-5 flex items-center gap-5">
      <div className="relative shrink-0">
        <span className="flex h-20 w-20 items-center justify-center rounded-full bg-primary font-manrope text-4xl font-semibold leading-none text-primary-foreground sm:h-24 sm:w-24 sm:text-5xl">
          J
        </span>
        <button
          type="button"
          aria-label="Change profile photo"
          className="absolute -bottom-0.5 -right-0.5 flex h-8 w-8 items-center justify-center rounded-full border border-[#e7d5b5] bg-white text-foreground shadow-sm transition-colors hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        >
          <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
        </button>
      </div>

      <div className="min-w-0">
        <p className="text-xl font-extrabold text-foreground sm:text-2xl">Jitin K</p>
        <p className="mt-0.5 truncate text-sm text-muted-foreground">
          you@example.com
        </p>
        <span className="mt-2 inline-flex items-center gap-1.5 rounded-full bg-[#e6f3e2] px-2.5 py-1 text-xs font-extrabold text-basil">
          <CheckCircle2
            className="h-3.5 w-3.5 fill-basil text-white"
            aria-hidden="true"
          />
          Verified
        </span>
      </div>
    </div>
  </section>
);

export default ProfileSummary;
