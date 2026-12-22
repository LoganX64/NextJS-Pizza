"use client";

import { useState } from "react";
import Image from "next/image";
import {
  CheckCircle2,
  Loader2,
  Pencil,
  Save,
  ShieldAlert,
  UserRound,
  X,
} from "lucide-react";

import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useSession } from "@/components/providers/session-provider";
import { endpoints } from "@/lib/api";
import type { Gender, UpdateUserRequest } from "@/lib/api/types";
import { getErrorMessage, getFieldErrors } from "@/lib/errors";
import { formatDateTime, getInitials } from "@/lib/format";
import { cn } from "@/lib/utils";

const AVATAR_OPTIONS = [
  { key: "neutral-default", label: "Neutral" },
  { key: "male-default", label: "Male" },
  { key: "female-default", label: "Female" },
] as const;

const GENDER_OPTIONS: { value: Gender | "none"; label: string }[] = [
  { value: "none", label: "Prefer not to say" },
  { value: "male", label: "Male" },
  { value: "female", label: "Female" },
  { value: "other", label: "Other" },
];

const GENDER_LABELS: Record<Gender, string> = {
  male: "Male",
  female: "Female",
  other: "Other",
};

const FIELD_CLASS =
  "h-11 w-full rounded-xl border border-[#e7d5b5] bg-white px-3.5 text-sm text-foreground outline-none transition-colors placeholder:text-muted-foreground/80 focus:border-primary/60 focus:ring-2 focus:ring-primary/15";

function isValidIndianMobile(value: string): boolean {
  const cleaned = value.trim().replace(/[\s-]/g, "");
  const digits = cleaned
    .replace(/^\+91/, "")
    .replace(/^91(?=\d{10}$)/, "")
    .replace(/^0(?=\d{10}$)/, "");
  return /^[6-9]\d{9}$/.test(digits);
}

/** Personal information card shown at the top of the profile dashboard. */
const ProfileSummary = () => {
  const { user, setUser } = useSession();

  const [editing, setEditing] = useState(false);
  const [fullName, setFullName] = useState("");
  const [phone, setPhone] = useState("");
  const [gender, setGender] = useState<Gender | "none">("none");
  const [avatarKey, setAvatarKey] = useState<string>("neutral-default");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  if (!user) return null;

  const avatarSrc = AVATAR_OPTIONS.some((option) => option.key === user.avatarKey)
    ? `/avatars/${user.avatarKey}.svg`
    : null;

  const startEditing = () => {
    setFullName(user.fullName ?? "");
    setPhone(user.phone ?? "");
    setGender(user.gender ?? "none");
    setAvatarKey(user.avatarKey || "neutral-default");
    setFieldErrors({});
    setError("");
    setNotice("");
    setEditing(true);
  };

  const cancelEditing = () => {
    setEditing(false);
    setFieldErrors({});
    setError("");
  };

  const handleSave = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (saving) return;

    const nextErrors: Record<string, string> = {};
    const trimmedName = fullName.trim();
    if (trimmedName.length < 2 || trimmedName.length > 120) {
      nextErrors.fullName = "Full name must be between 2 and 120 characters.";
    }
    const trimmedPhone = phone.trim();
    if (trimmedPhone && !isValidIndianMobile(trimmedPhone)) {
      nextErrors.phone = "Enter a valid 10-digit Indian mobile number.";
    }

    setFieldErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;

    const body: UpdateUserRequest = {
      fullName: trimmedName,
      phone: trimmedPhone || null,
      gender: gender === "none" ? null : gender,
      avatarKey,
    };

    setSaving(true);
    setError("");
    try {
      const updated = await endpoints.users.updateMe(body);
      setUser(updated);
      setEditing(false);
      setNotice("Profile updated successfully.");
    } catch (err) {
      const mapped = getFieldErrors(err);
      if (Object.keys(mapped).length > 0) {
        setFieldErrors(mapped);
      } else {
        setError(getErrorMessage(err, "Unable to update your profile. Please try again."));
      }
    } finally {
      setSaving(false);
    }
  };

  return (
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
        {editing ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={cancelEditing}
            disabled={saving}
            className="h-auto rounded-full border-[#e7d5b5] bg-white px-4 py-2 text-xs font-semibold text-foreground shadow-sm hover:bg-[#faf5ec] hover:text-foreground"
          >
            <X className="h-4 w-4" aria-hidden="true" />
            Cancel
          </Button>
        ) : (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={startEditing}
            className="h-auto rounded-full border-[#e7d5b5] bg-white px-4 py-2 text-xs font-semibold text-foreground shadow-sm hover:bg-[#faf5ec] hover:text-foreground"
          >
            <Pencil className="h-4 w-4" aria-hidden="true" />
            Edit Profile
          </Button>
        )}
      </div>

      {notice && !editing && (
        <p
          role="status"
          className="mt-4 rounded-xl border border-basil/20 bg-[#e6f3e2] px-3 py-2 text-xs font-semibold text-basil"
        >
          {notice}
        </p>
      )}

      {editing ? (
        <form onSubmit={handleSave} className="mt-5 space-y-4" noValidate>
          <div>
            <p className="text-xs font-semibold text-foreground/80">Avatar</p>
            <div className="mt-2 flex flex-wrap items-center gap-3">
              {AVATAR_OPTIONS.map((option) => {
                const selected = avatarKey === option.key;
                return (
                  <button
                    key={option.key}
                    type="button"
                    onClick={() => setAvatarKey(option.key)}
                    aria-pressed={selected}
                    className={cn(
                      "flex flex-col items-center gap-1.5 rounded-2xl border p-2 transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
                      selected
                        ? "border-primary bg-primary/5 ring-1 ring-primary/30"
                        : "border-[#e7d5b5] bg-white hover:border-primary/40"
                    )}
                  >
                    <Image
                      src={`/avatars/${option.key}.svg`}
                      alt=""
                      width={56}
                      height={56}
                      unoptimized
                      className="h-14 w-14 rounded-full bg-[#f4e7cd]"
                    />
                    <span className="text-[11px] font-semibold text-foreground">
                      {option.label}
                    </span>
                  </button>
                );
              })}
            </div>
            {fieldErrors.avatarKey && (
              <p className="mt-1.5 text-xs font-medium text-destructive">
                {fieldErrors.avatarKey}
              </p>
            )}
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <Label htmlFor="profile-full-name" className="text-xs font-semibold text-foreground/80">
                Full name
              </Label>
              <input
                id="profile-full-name"
                type="text"
                value={fullName}
                onChange={(event) => {
                  setFullName(event.target.value);
                  setFieldErrors((prev) => {
                    if (!prev.fullName) return prev;
                    const next = { ...prev };
                    delete next.fullName;
                    return next;
                  });
                }}
                placeholder="Your full name"
                autoComplete="name"
                maxLength={120}
                aria-invalid={Boolean(fieldErrors.fullName)}
                className={cn(FIELD_CLASS, "mt-1.5")}
              />
              {fieldErrors.fullName && (
                <p className="mt-1 text-xs font-medium text-destructive">
                  {fieldErrors.fullName}
                </p>
              )}
            </div>

            <div>
              <Label htmlFor="profile-phone" className="text-xs font-semibold text-foreground/80">
                Phone number
              </Label>
              <input
                id="profile-phone"
                type="tel"
                value={phone}
                onChange={(event) => {
                  setPhone(event.target.value);
                  setFieldErrors((prev) => {
                    if (!prev.phone) return prev;
                    const next = { ...prev };
                    delete next.phone;
                    return next;
                  });
                }}
                placeholder="+91 98765 43210"
                autoComplete="tel"
                aria-invalid={Boolean(fieldErrors.phone)}
                className={cn(FIELD_CLASS, "mt-1.5")}
              />
              {fieldErrors.phone ? (
                <p className="mt-1 text-xs font-medium text-destructive">
                  {fieldErrors.phone}
                </p>
              ) : (
                <p className="mt-1 text-[11px] text-muted-foreground">
                  Optional. Leave blank to remove your phone number.
                </p>
              )}
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <Label htmlFor="profile-gender" className="text-xs font-semibold text-foreground/80">
                Gender
              </Label>
              <Select
                value={gender}
                onValueChange={(value) => setGender(value as Gender | "none")}
              >
                <SelectTrigger
                  id="profile-gender"
                  className={cn(FIELD_CLASS, "mt-1.5 text-left")}
                  aria-invalid={Boolean(fieldErrors.gender)}
                >
                  <SelectValue placeholder="Select gender" />
                </SelectTrigger>
                <SelectContent>
                  {GENDER_OPTIONS.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {fieldErrors.gender && (
                <p className="mt-1 text-xs font-medium text-destructive">
                  {fieldErrors.gender}
                </p>
              )}
            </div>

            <div>
              <Label className="text-xs font-semibold text-foreground/80">Email</Label>
              <div className="mt-1.5 flex h-11 items-center rounded-xl border border-[#e7d5b5] bg-[#f7f4ed] px-3.5 text-sm text-muted-foreground">
                {user.email}
              </div>
              <p className="mt-1 text-[11px] text-muted-foreground">
                Email cannot be changed.
              </p>
            </div>
          </div>

          {error && (
            <p role="alert" className="text-xs font-semibold text-destructive">
              {error}
            </p>
          )}

          <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
            <Button type="button" variant="outline" onClick={cancelEditing} disabled={saving}>
              Cancel
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? (
                <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
              ) : (
                <Save className="h-4 w-4" aria-hidden="true" />
              )}
              {saving ? "Saving…" : "Save Changes"}
            </Button>
          </div>
        </form>
      ) : (
        <>
          <div className="mt-5 flex items-center gap-5">
            <div className="relative shrink-0">
              {avatarSrc ? (
                <Image
                  src={avatarSrc}
                  alt={`${user.fullName} avatar`}
                  width={96}
                  height={96}
                  unoptimized
                  className="h-20 w-20 rounded-full border border-[#e7d5b5] bg-[#f4e7cd] object-cover sm:h-24 sm:w-24"
                />
              ) : (
                <span className="flex h-20 w-20 items-center justify-center rounded-full bg-primary font-manrope text-4xl font-semibold leading-none text-primary-foreground sm:h-24 sm:w-24 sm:text-5xl">
                  {getInitials(user.fullName)}
                </span>
              )}
            </div>

            <div className="min-w-0">
              <p className="truncate text-xl font-extrabold text-foreground sm:text-2xl">
                {user.fullName}
              </p>
              <p className="mt-0.5 truncate text-sm text-muted-foreground">{user.email}</p>
              <div className="mt-2 flex flex-wrap items-center gap-2">
                {user.emailVerified ? (
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-[#e6f3e2] px-2.5 py-1 text-xs font-extrabold text-basil">
                    <CheckCircle2
                      className="h-3.5 w-3.5 fill-basil text-white"
                      aria-hidden="true"
                    />
                    Verified
                  </span>
                ) : (
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-amber-100 px-2.5 py-1 text-xs font-extrabold text-amber-900">
                    <ShieldAlert className="h-3.5 w-3.5" aria-hidden="true" />
                    Unverified
                  </span>
                )}
                {user.role === "admin" && (
                  <span className="rounded-full bg-[#f0ece2] px-2.5 py-1 text-xs font-bold text-foreground/80">
                    Admin
                  </span>
                )}
              </div>
            </div>
          </div>

          <dl className="mt-5 grid gap-x-6 gap-y-3 border-t border-dashed border-[#e7d5b5]/80 pt-4 text-sm sm:grid-cols-2">
            <div>
              <dt className="text-xs font-semibold text-muted-foreground">Phone</dt>
              <dd className="mt-0.5 font-semibold text-foreground">
                {user.phone || "Not added"}
              </dd>
            </div>
            <div>
              <dt className="text-xs font-semibold text-muted-foreground">Gender</dt>
              <dd className="mt-0.5 font-semibold text-foreground">
                {user.gender ? GENDER_LABELS[user.gender] : "Not specified"}
              </dd>
            </div>
            <div>
              <dt className="text-xs font-semibold text-muted-foreground">Member since</dt>
              <dd className="mt-0.5 font-semibold text-foreground">
                {formatDateTime(user.createdAt, { withTime: false }) || "—"}
              </dd>
            </div>
            <div>
              <dt className="text-xs font-semibold text-muted-foreground">Account type</dt>
              <dd className="mt-0.5 font-semibold capitalize text-foreground">{user.role}</dd>
            </div>
          </dl>
        </>
      )}
    </section>
  );
};

export default ProfileSummary;
