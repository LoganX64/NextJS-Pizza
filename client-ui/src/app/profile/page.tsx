import type { Metadata } from "next";

import AccountSettings from "@/components/account/account-settings";
import AccountShell from "@/components/account/account-shell";
import DeliveryAddresses from "@/components/account/delivery-addresses";
import ProfileSummary from "@/components/account/profile-summary";
import PromoBanner from "@/components/account/promo-banner";
import { AuthGuard } from "@/components/auth/require-auth";

export const metadata: Metadata = {
  title: "My Profile",
  description:
    "Manage your Pizzaiolo account details, delivery addresses and preferences.",
  robots: {
    index: false,
    follow: false,
  },
};

export default function ProfilePage() {
  return (
    <AuthGuard>
      <AccountShell
        active="profile"
        title="My"
        accent="Profile"
        subtitle="Manage your account details and preferences."
      >
        <ProfileSummary />

        <div className="mt-6 grid gap-6 lg:grid-cols-2">
          <DeliveryAddresses />
          <AccountSettings />
        </div>

        <PromoBanner
          className="mt-6"
          title="Good Food."
          accentTitle="Great Mood."
        />
      </AccountShell>
    </AuthGuard>
  );
}
