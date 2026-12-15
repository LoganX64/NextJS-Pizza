"use client";

import { useState } from "react";
import { Bell, Globe, Settings, ShieldCheck } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { cn } from "@/lib/utils";

/** Notification, password and language preferences for the account. */
const AccountSettings = () => {
  const [notificationsEnabled, setNotificationsEnabled] = useState(true);

  return (
    <section className="h-full rounded-[22px] border border-[#e7d5b5]/80 bg-white/90 p-5 shadow-sm sm:p-6">
      <div className="flex items-center gap-3">
        <Settings
          className="h-5 w-5 text-basil sm:h-6 sm:w-6 [&>circle]:fill-white [&>path]:fill-basil"
          aria-hidden="true"
        />
        <h2 className="font-display text-lg font-bold text-foreground sm:text-xl">
          Account Settings
        </h2>
      </div>

      <div className="mt-3 divide-y divide-[#e7d5b5]/70">
        <div className="flex items-start gap-3 py-4">
          <Bell
            className="mt-0.5 h-5 w-5 shrink-0 text-foreground/80"
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1">
            <p className="text-sm font-bold text-foreground">Notifications</p>
            <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">
              Get updates about your orders
            </p>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={notificationsEnabled}
            aria-label="Notifications"
            onClick={() => setNotificationsEnabled((enabled) => !enabled)}
            className={cn(
              "relative mt-1 h-6 w-11 shrink-0 rounded-full transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
              notificationsEnabled ? "bg-primary" : "bg-[#d9d5cc]"
            )}
          >
            <span
              className={cn(
                "absolute top-0.5 h-5 w-5 rounded-full bg-white shadow transition-all",
                notificationsEnabled ? "left-[22px]" : "left-0.5"
              )}
            />
          </button>
        </div>

        <div className="flex items-start gap-3 py-4">
          <ShieldCheck
            className="mt-0.5 h-5 w-5 shrink-0 text-foreground/80"
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1">
            <p className="text-sm font-bold text-foreground">Password</p>
            <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">
              Change your password
            </p>
          </div>
          <Button
            variant="outline"
            size="sm"
            className="h-auto shrink-0 rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5"
          >
            Change
          </Button>
        </div>

        <div className="flex items-start gap-3 py-4">
          <Globe
            className="mt-0.5 h-5 w-5 shrink-0 text-foreground/80"
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1">
            <p className="text-sm font-bold text-foreground">Language</p>
            <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">
              Choose your preferred language
            </p>
          </div>
          <Select defaultValue="english">
            <SelectTrigger
              aria-label="Preferred language"
              className="h-9 w-auto min-w-[104px] shrink-0 rounded-full border-[#e7d5b5] bg-white px-3 text-xs font-semibold text-foreground focus:ring-primary/40"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent align="end" className="border-[#e7d5b5]">
              <SelectItem value="english">English</SelectItem>
              <SelectItem value="hindi">हिन्दी</SelectItem>
              <SelectItem value="marathi">मराठी</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>
    </section>
  );
};

export default AccountSettings;
