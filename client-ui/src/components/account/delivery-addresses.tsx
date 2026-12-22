"use client";

import { useCallback, useEffect, useState } from "react";
import { Briefcase, Home, Loader2, MapPin, Pencil, Plus, Star, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { AddressForm } from "@/components/account/address-form";
import { endpoints } from "@/lib/api";
import type { Address, AddressInput } from "@/lib/api/types";
import { getErrorMessage } from "@/lib/errors";

const MAX_ADDRESSES = 5;

function addressIcon(label?: string | null) {
  const normalized = (label ?? "").toLowerCase();
  if (normalized.includes("home")) return Home;
  if (normalized.includes("office") || normalized.includes("work")) return Briefcase;
  return MapPin;
}

/** Delivery address list with add, edit and remove actions. */
const DeliveryAddresses = () => {
  const [addresses, setAddresses] = useState<Address[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [reloadKey, setReloadKey] = useState(0);

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Address | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<Address | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState("");

  const [defaultingId, setDefaultingId] = useState("");
  const [actionError, setActionError] = useState("");

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");
    endpoints.addresses
      .list()
      .then((response) => {
        if (cancelled) return;
        setAddresses(response.data ?? []);
      })
      .catch((err) => {
        if (cancelled) return;
        setAddresses([]);
        setError(getErrorMessage(err, "Unable to load your delivery addresses."));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [reloadKey]);

  const reload = useCallback(() => {
    setReloadKey((key) => key + 1);
  }, []);

  const openAdd = () => {
    setEditing(null);
    setFormOpen(true);
  };

  const openEdit = (address: Address) => {
    setEditing(address);
    setFormOpen(true);
  };

  const handleSave = async (input: AddressInput) => {
    if (editing) {
      await endpoints.addresses.update(editing.id, input);
    } else {
      await endpoints.addresses.create(input);
    }
    setFormOpen(false);
    setEditing(null);
    reload();
  };

  const handleSetDefault = async (address: Address) => {
    if (defaultingId) return;
    setDefaultingId(address.id);
    setActionError("");
    try {
      await endpoints.addresses.setDefault(address.id);
      reload();
    } catch (err) {
      setActionError(getErrorMessage(err, "Unable to set this as your default address."));
    } finally {
      setDefaultingId("");
    }
  };

  const handleDelete = async () => {
    if (!deleteTarget || deleting) return;
    setDeleting(true);
    setDeleteError("");
    try {
      await endpoints.addresses.remove(deleteTarget.id);
      setDeleteTarget(null);
      reload();
    } catch (err) {
      setDeleteError(getErrorMessage(err, "Unable to delete this address. Please try again."));
    } finally {
      setDeleting(false);
    }
  };

  const atLimit = addresses.length >= MAX_ADDRESSES;

  return (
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
          type="button"
          variant="outline"
          size="sm"
          onClick={openAdd}
          disabled={atLimit || loading}
          title={atLimit ? "You can save up to 5 addresses." : undefined}
          className="h-auto rounded-full border-primary/60 px-4 py-2 text-xs font-bold text-primary hover:bg-primary/5"
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          Add New Address
        </Button>
      </div>

      {atLimit && (
        <p className="mt-3 rounded-xl bg-[#f5efe2] px-3 py-2 text-xs text-muted-foreground">
          You have saved the maximum of {MAX_ADDRESSES} addresses. Delete one to add another.
        </p>
      )}

      {actionError && (
        <p
          role="alert"
          className="mt-3 rounded-xl border border-destructive/30 bg-red-50/60 px-3 py-2 text-xs font-semibold text-destructive"
        >
          {actionError}
        </p>
      )}

      {loading ? (
        <div className="mt-4 space-y-3" aria-busy="true">
          {Array.from({ length: 2 }).map((_, index) => (
            <div key={index} className="flex items-start gap-3 py-2">
              <div className="h-5 w-5 shrink-0 animate-pulse rounded-full bg-muted" />
              <div className="flex-1 space-y-2">
                <div className="h-4 w-1/2 animate-pulse rounded bg-muted" />
                <div className="h-3 w-3/4 animate-pulse rounded bg-muted" />
              </div>
            </div>
          ))}
        </div>
      ) : error ? (
        <div
          role="alert"
          className="mt-4 rounded-xl border border-destructive/30 bg-red-50/60 px-4 py-3 text-sm text-destructive"
        >
          <p>{error}</p>
          <Button type="button" variant="outline" size="sm" className="mt-2" onClick={reload}>
            Try again
          </Button>
        </div>
      ) : addresses.length === 0 ? (
        <div className="mt-4 rounded-xl border border-dashed border-[#e7d5b5] bg-[#fffcf6] px-4 py-8 text-center">
          <MapPin className="mx-auto h-8 w-8 text-basil/70" aria-hidden="true" />
          <p className="mt-2 text-sm font-semibold text-foreground">No saved addresses yet</p>
          <p className="mt-1 text-xs text-muted-foreground">
            Add a Delhi delivery address to speed up checkout.
          </p>
        </div>
      ) : (
        <ul className="mt-3 divide-y divide-[#e7d5b5]/70">
          {addresses.map((address) => {
            const Icon = addressIcon(address.label);
            const isDefaulting = defaultingId === address.id;
            const lines = [
              [address.line1, address.line2].filter(Boolean).join(", "),
              `${address.city}, ${address.state} ${address.postalCode}`,
            ].filter(Boolean);

            return (
              <li key={address.id} className="flex items-start gap-3 py-4 last:pb-1">
                <Icon
                  className="mt-0.5 h-5 w-5 shrink-0 text-foreground/80"
                  aria-hidden="true"
                />
                <div className="min-w-0 flex-1 text-sm">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <p className="font-bold text-foreground">
                      {address.label || address.recipientName}
                    </p>
                    {address.isDefault && (
                      <span className="rounded-full bg-[#e6f3e2] px-2.5 py-0.5 text-[11px] font-extrabold text-basil">
                        Default
                      </span>
                    )}
                  </div>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {address.recipientName} · {address.phone}
                  </p>
                  {lines.map((line) => (
                    <p key={line} className="leading-relaxed text-muted-foreground">
                      {line}
                    </p>
                  ))}
                  {!address.isDefault && (
                    <button
                      type="button"
                      onClick={() => void handleSetDefault(address)}
                      disabled={Boolean(defaultingId)}
                      className="mt-2 inline-flex items-center gap-1.5 text-xs font-bold text-basil transition-colors hover:text-primary disabled:cursor-not-allowed disabled:opacity-60"
                    >
                      {isDefaulting ? (
                        <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                      ) : (
                        <Star className="h-3.5 w-3.5" aria-hidden="true" />
                      )}
                      {isDefaulting ? "Setting default…" : "Set as default"}
                    </button>
                  )}
                </div>

                <div className="flex shrink-0 items-center gap-1">
                  <button
                    type="button"
                    onClick={() => openEdit(address)}
                    aria-label={`Edit ${address.label || address.recipientName}`}
                    className="flex h-8 w-8 items-center justify-center rounded-full text-foreground/70 transition-colors hover:bg-primary/10 hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <Pencil className="h-4 w-4" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setDeleteError("");
                      setDeleteTarget(address);
                    }}
                    aria-label={`Delete ${address.label || address.recipientName}`}
                    className="flex h-8 w-8 items-center justify-center rounded-full text-primary transition-colors hover:bg-primary/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <Trash2 className="h-4 w-4" aria-hidden="true" />
                  </button>
                </div>
              </li>
            );
          })}
        </ul>
      )}

      <Dialog
        open={formOpen}
        onOpenChange={(open) => {
          setFormOpen(open);
          if (!open) setEditing(null);
        }}
      >
        <DialogContent className="max-h-[90vh] max-w-xl overflow-y-auto rounded-2xl border-[#e7d5b5] bg-[#fffdf9]">
          <DialogHeader>
            <DialogTitle className="font-display text-2xl font-bold italic text-basil">
              {editing ? "Edit Delivery Address" : "Add Delivery Address"}
            </DialogTitle>
            <DialogDescription className="text-sm text-muted-foreground">
              We currently deliver within Delhi only.
            </DialogDescription>
          </DialogHeader>
          <AddressForm
            key={editing?.id ?? "new"}
            initial={editing ?? undefined}
            submitLabel={editing ? "Save Changes" : "Add Address"}
            onCancel={() => {
              setFormOpen(false);
              setEditing(null);
            }}
            onSubmit={handleSave}
          />
        </DialogContent>
      </Dialog>

      <Dialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open && !deleting) {
            setDeleteTarget(null);
            setDeleteError("");
          }
        }}
      >
        <DialogContent className="max-w-md rounded-2xl border-[#e7d5b5] bg-[#fffdf9]">
          <DialogHeader>
            <DialogTitle className="font-display text-2xl font-bold italic text-basil">
              Delete Address?
            </DialogTitle>
            <DialogDescription className="text-sm text-muted-foreground">
              {deleteTarget
                ? `Remove ${deleteTarget.label || deleteTarget.recipientName} (${
                    deleteTarget.line1
                  }, ${deleteTarget.city} ${deleteTarget.postalCode}) from your address book?`
                : ""}
            </DialogDescription>
          </DialogHeader>

          {deleteError && (
            <p role="alert" className="text-xs font-semibold text-destructive">
              {deleteError}
            </p>
          )}

          <DialogFooter className="gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                setDeleteTarget(null);
                setDeleteError("");
              }}
              disabled={deleting}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="destructive"
              onClick={() => void handleDelete()}
              disabled={deleting}
            >
              {deleting ? "Deleting…" : "Delete Address"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
};

export default DeliveryAddresses;
