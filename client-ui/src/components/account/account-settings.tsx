"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import {
  Bell,
  Globe,
  Loader2,
  MonitorSmartphone,
  RefreshCw,
  Settings,
  ShieldCheck,
  Trash2,
  UserX,
} from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useSession } from "@/components/providers/session-provider";
import { useSiteConfig } from "@/components/providers/site-config-provider";
import { endpoints } from "@/lib/api";
import type { Language, Session } from "@/lib/api/types";
import { getErrorMessage, getFieldErrors } from "@/lib/errors";
import { formatDateTime } from "@/lib/format";
import { cn } from "@/lib/utils";

const FIELD_CLASS =
  "h-11 w-full rounded-xl border border-[#e7d5b5] bg-white px-3.5 text-sm text-foreground outline-none transition-colors placeholder:text-muted-foreground/80 focus:border-primary/60 focus:ring-2 focus:ring-primary/15";

function isValidPassword(password: string): boolean {
  return (
    password.length >= 8 &&
    password.length <= 200 &&
    /[A-Za-z]/.test(password) &&
    /\d/.test(password)
  );
}

/** Notification, password, session and language preferences for the account. */
const AccountSettings = () => {
  const router = useRouter();
  const { config } = useSiteConfig();
  const timeZone = config.restaurant.timezone;
  const { user, setUser, clearSession } = useSession();

  const [prefPending, setPrefPending] = useState<"notifications" | "language" | null>(
    null
  );
  const [prefError, setPrefError] = useState("");

  const [passwordOpen, setPasswordOpen] = useState(false);
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [passwordErrors, setPasswordErrors] = useState<Record<string, string>>({});
  const [passwordError, setPasswordError] = useState("");
  const [changingPassword, setChangingPassword] = useState(false);
  const [passwordNotice, setPasswordNotice] = useState("");

  const [sessionsOpen, setSessionsOpen] = useState(false);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [sessionsLoading, setSessionsLoading] = useState(false);
  const [sessionsError, setSessionsError] = useState("");
  const [revokingId, setRevokingId] = useState("");

  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deletePassword, setDeletePassword] = useState("");
  const [deleteError, setDeleteError] = useState("");
  const [deleteFieldError, setDeleteFieldError] = useState("");
  const [deleting, setDeleting] = useState(false);

  const notificationsEnabled = user?.notificationsEnabled ?? true;
  const language: Language = user?.language ?? "english";

  const updatePreferences = async (
    key: "notifications" | "language",
    body: { notificationsEnabled?: boolean; language?: Language }
  ) => {
    if (prefPending) return;
    setPrefPending(key);
    setPrefError("");
    try {
      const updated = await endpoints.users.updatePreferences(body);
      setUser(updated);
    } catch (err) {
      setPrefError(getErrorMessage(err, "Unable to update your preferences. Please try again."));
    } finally {
      setPrefPending(null);
    }
  };

  const openPasswordDialog = () => {
    setCurrentPassword("");
    setNewPassword("");
    setConfirmPassword("");
    setPasswordErrors({});
    setPasswordError("");
    setPasswordOpen(true);
  };

  const handleChangePassword = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (changingPassword) return;

    const nextErrors: Record<string, string> = {};
    if (!currentPassword) nextErrors.currentPassword = "Current password is required.";
    if (!isValidPassword(newPassword)) {
      nextErrors.newPassword =
        "Password must be 8 to 200 characters and include a letter and a number.";
    }
    if (confirmPassword !== newPassword) {
      nextErrors.confirmPassword = "Passwords do not match.";
    }

    setPasswordErrors(nextErrors);
    if (Object.keys(nextErrors).length > 0) return;

    setChangingPassword(true);
    setPasswordError("");
    try {
      await endpoints.auth.changePassword({ currentPassword, newPassword });
      setPasswordOpen(false);
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setPasswordNotice("Password updated. Other devices have been signed out.");
    } catch (err) {
      const mapped = getFieldErrors(err);
      if (Object.keys(mapped).length > 0) {
        setPasswordErrors(mapped);
      } else {
        setPasswordError(getErrorMessage(err, "Unable to change your password. Please try again."));
      }
    } finally {
      setChangingPassword(false);
    }
  };

  const loadSessions = useCallback(async () => {
    setSessionsLoading(true);
    setSessionsError("");
    try {
      const response = await endpoints.auth.listSessions();
      setSessions(response.data ?? []);
    } catch (err) {
      setSessions([]);
      setSessionsError(getErrorMessage(err, "Unable to load your active sessions."));
    } finally {
      setSessionsLoading(false);
    }
  }, []);

  useEffect(() => {
    if (sessionsOpen) void loadSessions();
  }, [sessionsOpen, loadSessions]);

  const handleRevoke = async (session: Session) => {
    if (revokingId) return;
    setRevokingId(session.id);
    setSessionsError("");
    try {
      await endpoints.auth.revokeSession(session.id);
      if (session.current) {
        setSessionsOpen(false);
        clearSession();
        router.replace("/login");
        return;
      }
      setSessions((prev) => prev.filter((item) => item.id !== session.id));
    } catch (err) {
      setSessionsError(getErrorMessage(err, "Unable to revoke this session. Please try again."));
    } finally {
      setRevokingId("");
    }
  };

  const openDeleteDialog = () => {
    setDeletePassword("");
    setDeleteError("");
    setDeleteFieldError("");
    setDeleteOpen(true);
  };

  const handleDeleteAccount = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (deleting) return;
    if (!deletePassword) {
      setDeleteFieldError("Password is required.");
      return;
    }

    setDeleting(true);
    setDeleteError("");
    setDeleteFieldError("");
    try {
      await endpoints.users.deleteMe({ password: deletePassword });
      setDeleteOpen(false);
      clearSession();
      router.replace("/");
    } catch (err) {
      const mapped = getFieldErrors(err);
      if (mapped.password) {
        setDeleteFieldError(mapped.password);
      } else {
        setDeleteError(getErrorMessage(err, "Unable to delete your account. Please try again."));
      }
    } finally {
      setDeleting(false);
    }
  };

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

      {passwordNotice && (
        <p
          role="status"
          className="mt-3 rounded-xl border border-basil/20 bg-[#e6f3e2] px-3 py-2 text-xs font-semibold text-basil"
        >
          {passwordNotice}
        </p>
      )}

      {prefError && (
        <p
          role="alert"
          className="mt-3 rounded-xl border border-destructive/30 bg-red-50/60 px-3 py-2 text-xs font-semibold text-destructive"
        >
          {prefError}
        </p>
      )}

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
            disabled={prefPending !== null}
            onClick={() =>
              void updatePreferences("notifications", {
                notificationsEnabled: !notificationsEnabled,
              })
            }
            className={cn(
              "relative mt-1 h-6 w-11 shrink-0 rounded-full transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60",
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
            type="button"
            variant="outline"
            size="sm"
            onClick={openPasswordDialog}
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
          <Select
            value={language}
            disabled={prefPending !== null}
            onValueChange={(value) =>
              void updatePreferences("language", { language: value as Language })
            }
          >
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

        <div className="flex items-start gap-3 py-4">
          <MonitorSmartphone
            className="mt-0.5 h-5 w-5 shrink-0 text-foreground/80"
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1">
            <p className="text-sm font-bold text-foreground">Devices &amp; Sessions</p>
            <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">
              Review and revoke signed-in devices
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setSessionsOpen(true)}
            className="h-auto shrink-0 rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5"
          >
            Manage
          </Button>
        </div>

        <div className="flex items-start gap-3 py-4 last:pb-1">
          <UserX
            className="mt-0.5 h-5 w-5 shrink-0 text-primary"
            aria-hidden="true"
          />
          <div className="min-w-0 flex-1">
            <p className="text-sm font-bold text-foreground">Delete Account</p>
            <p className="mt-0.5 text-xs leading-relaxed text-muted-foreground">
              Permanently close your account
            </p>
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={openDeleteDialog}
            className="h-auto shrink-0 rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5"
          >
            <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
            Delete
          </Button>
        </div>
      </div>

      {/* Change password dialog */}
      <Dialog
        open={passwordOpen}
        onOpenChange={(open) => {
          if (!changingPassword) setPasswordOpen(open);
        }}
      >
        <DialogContent className="max-w-md rounded-2xl border-[#e7d5b5] bg-[#fffdf9]">
          <DialogHeader>
            <DialogTitle className="font-display text-2xl font-bold italic text-basil">
              Change Password
            </DialogTitle>
            <DialogDescription className="text-sm text-muted-foreground">
              Changing your password signs out all other devices.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleChangePassword} className="space-y-4" noValidate>
            <div>
              <Label htmlFor="current-password" className="text-xs font-semibold text-foreground/80">
                Current password
              </Label>
              <input
                id="current-password"
                type="password"
                value={currentPassword}
                onChange={(event) => {
                  setCurrentPassword(event.target.value);
                  setPasswordErrors((prev) => {
                    if (!prev.currentPassword) return prev;
                    const next = { ...prev };
                    delete next.currentPassword;
                    return next;
                  });
                }}
                autoComplete="current-password"
                aria-invalid={Boolean(passwordErrors.currentPassword)}
                className={cn(FIELD_CLASS, "mt-1.5")}
              />
              {passwordErrors.currentPassword && (
                <p className="mt-1 text-xs font-medium text-destructive">
                  {passwordErrors.currentPassword}
                </p>
              )}
            </div>

            <div>
              <Label htmlFor="new-password" className="text-xs font-semibold text-foreground/80">
                New password
              </Label>
              <input
                id="new-password"
                type="password"
                value={newPassword}
                onChange={(event) => {
                  setNewPassword(event.target.value);
                  setPasswordErrors((prev) => {
                    if (!prev.newPassword) return prev;
                    const next = { ...prev };
                    delete next.newPassword;
                    return next;
                  });
                }}
                autoComplete="new-password"
                aria-invalid={Boolean(passwordErrors.newPassword)}
                className={cn(FIELD_CLASS, "mt-1.5")}
              />
              {passwordErrors.newPassword ? (
                <p className="mt-1 text-xs font-medium text-destructive">
                  {passwordErrors.newPassword}
                </p>
              ) : (
                <p className="mt-1 text-[11px] text-muted-foreground">
                  8–200 characters with at least one letter and one number.
                </p>
              )}
            </div>

            <div>
              <Label htmlFor="confirm-password" className="text-xs font-semibold text-foreground/80">
                Confirm new password
              </Label>
              <input
                id="confirm-password"
                type="password"
                value={confirmPassword}
                onChange={(event) => {
                  setConfirmPassword(event.target.value);
                  setPasswordErrors((prev) => {
                    if (!prev.confirmPassword) return prev;
                    const next = { ...prev };
                    delete next.confirmPassword;
                    return next;
                  });
                }}
                autoComplete="new-password"
                aria-invalid={Boolean(passwordErrors.confirmPassword)}
                className={cn(FIELD_CLASS, "mt-1.5")}
              />
              {passwordErrors.confirmPassword && (
                <p className="mt-1 text-xs font-medium text-destructive">
                  {passwordErrors.confirmPassword}
                </p>
              )}
            </div>

            {passwordError && (
              <p role="alert" className="text-xs font-semibold text-destructive">
                {passwordError}
              </p>
            )}

            <DialogFooter className="gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setPasswordOpen(false)}
                disabled={changingPassword}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={changingPassword}>
                {changingPassword ? (
                  <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                ) : null}
                {changingPassword ? "Updating…" : "Update Password"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      {/* Active sessions dialog */}
      <Dialog
        open={sessionsOpen}
        onOpenChange={(open) => {
          if (!revokingId) setSessionsOpen(open);
        }}
      >
        <DialogContent className="max-h-[85vh] max-w-lg overflow-y-auto rounded-2xl border-[#e7d5b5] bg-[#fffdf9]">
          <DialogHeader>
            <DialogTitle className="font-display text-2xl font-bold italic text-basil">
              Active Sessions
            </DialogTitle>
            <DialogDescription className="text-sm text-muted-foreground">
              Devices currently signed in to your account. Revoking your current session
              signs you out immediately.
            </DialogDescription>
          </DialogHeader>

          {sessionsError && (
            <p role="alert" className="text-xs font-semibold text-destructive">
              {sessionsError}
            </p>
          )}

          {sessionsLoading ? (
            <div className="flex items-center justify-center gap-2 py-8 text-sm text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
              Loading sessions…
            </div>
          ) : sessions.length === 0 ? (
            <div className="rounded-xl border border-dashed border-[#e7d5b5] bg-white px-4 py-6 text-center">
              <p className="text-sm font-semibold text-foreground">No active sessions found</p>
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="mt-3"
                onClick={() => void loadSessions()}
              >
                <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                Refresh
              </Button>
            </div>
          ) : (
            <ul className="space-y-3">
              {sessions.map((session) => {
                const isRevoking = revokingId === session.id;
                const lastUsed = session.lastUsedAt || session.createdAt;
                return (
                  <li
                    key={session.id}
                    className="rounded-2xl border border-[#e7d5b5]/80 bg-white p-4 text-sm"
                  >
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <p className="font-bold text-foreground">
                            {session.userAgent?.trim() || "Unknown device"}
                          </p>
                          {session.current && (
                            <span className="rounded-full bg-[#e6f3e2] px-2.5 py-0.5 text-[11px] font-extrabold text-basil">
                              This device
                            </span>
                          )}
                        </div>
                        {session.ip && (
                          <p className="mt-0.5 text-xs text-muted-foreground">IP: {session.ip}</p>
                        )}
                        <p className="mt-1 text-xs text-muted-foreground">
                          Last used: {formatDateTime(lastUsed, { timeZone })}
                        </p>
                        <p className="mt-0.5 text-xs text-muted-foreground">
                          Signed in: {formatDateTime(session.createdAt, { timeZone })}
                        </p>
                      </div>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() => void handleRevoke(session)}
                        disabled={Boolean(revokingId)}
                        className="h-auto shrink-0 rounded-full border-primary/60 px-3.5 py-1.5 text-xs font-bold text-primary hover:bg-primary/5"
                      >
                        {isRevoking ? (
                          <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                        ) : null}
                        {isRevoking
                          ? "Revoking…"
                          : session.current
                            ? "Sign out"
                            : "Revoke"}
                      </Button>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </DialogContent>
      </Dialog>

      {/* Delete account dialog */}
      <Dialog
        open={deleteOpen}
        onOpenChange={(open) => {
          if (!deleting) setDeleteOpen(open);
        }}
      >
        <DialogContent className="max-w-md rounded-2xl border-[#e7d5b5] bg-[#fffdf9]">
          <DialogHeader>
            <DialogTitle className="font-display text-2xl font-bold italic text-basil">
              Delete Account?
            </DialogTitle>
            <DialogDescription className="text-sm text-muted-foreground">
              This permanently closes your account and signs you out of every device. Your
              past orders are retained for our records. This cannot be undone.
            </DialogDescription>
          </DialogHeader>

          <form onSubmit={handleDeleteAccount} className="space-y-4" noValidate>
            <div>
              <Label htmlFor="delete-password" className="text-xs font-semibold text-foreground/80">
                Enter your password to confirm
              </Label>
              <input
                id="delete-password"
                type="password"
                value={deletePassword}
                onChange={(event) => {
                  setDeletePassword(event.target.value);
                  setDeleteFieldError("");
                  setDeleteError("");
                }}
                autoComplete="current-password"
                aria-invalid={Boolean(deleteFieldError)}
                className={cn(FIELD_CLASS, "mt-1.5")}
              />
              {deleteFieldError && (
                <p className="mt-1 text-xs font-medium text-destructive">
                  {deleteFieldError}
                </p>
              )}
            </div>

            {deleteError && (
              <p role="alert" className="text-xs font-semibold text-destructive">
                {deleteError}
              </p>
            )}

            <DialogFooter className="gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setDeleteOpen(false)}
                disabled={deleting}
              >
                Keep Account
              </Button>
              <Button type="submit" variant="destructive" disabled={deleting}>
                {deleting ? (
                  <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                ) : (
                  <Trash2 className="h-4 w-4" aria-hidden="true" />
                )}
                {deleting ? "Deleting…" : "Delete Account"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </section>
  );
};

export default AccountSettings;
