'use client';

import { useState } from 'react';

import { Button } from '@/components/ui/button';
import { Label } from '@/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import type { AddressInput } from '@/lib/api/types';
import { getFieldErrors } from '@/lib/errors';
import { cn } from '@/lib/utils';

export const ADDRESS_FIELD_CLASS =
    'h-11 w-full rounded-xl border border-[#e7d5b5] bg-white px-3.5 text-sm text-foreground outline-none transition-colors placeholder:text-muted-foreground/80 focus:border-primary/60 focus:ring-2 focus:ring-primary/15';

const DELHI_STATES = ['Delhi', 'New Delhi'];

export type AddressFormValues = {
    label: string;
    recipientName: string;
    phone: string;
    line1: string;
    line2: string;
    city: string;
    state: string;
    postalCode: string;
    isDefault: boolean;
};

type AddressFormProps = {
    initial?: Partial<AddressInput>;
    onSubmit: (input: AddressInput) => Promise<void> | void;
    onCancel?: () => void;
    submitLabel?: string;
    submitting?: boolean;
    serverError?: string;
};

function initialValues(initial?: Partial<AddressInput>): AddressFormValues {
    return {
        label: initial?.label ?? '',
        recipientName: initial?.recipientName ?? '',
        phone: initial?.phone ?? '',
        line1: initial?.line1 ?? '',
        line2: initial?.line2 ?? '',
        city: initial?.city ?? 'New Delhi',
        state: initial?.state && DELHI_STATES.includes(initial.state) ? initial.state : 'Delhi',
        postalCode: initial?.postalCode ?? '',
        isDefault: initial?.isDefault ?? false,
    };
}

/** Shared Delhi delivery-address form used by the address book and checkout. */
export function AddressForm({
    initial,
    onSubmit,
    onCancel,
    submitLabel = 'Save Address',
    submitting = false,
    serverError,
}: AddressFormProps) {
    const [values, setValues] = useState<AddressFormValues>(() => initialValues(initial));
    const [errors, setErrors] = useState<Record<string, string>>({});
    const [formError, setFormError] = useState('');
    const [saving, setSaving] = useState(false);
    const busy = saving || submitting;

    const setField = <K extends keyof AddressFormValues>(key: K, value: AddressFormValues[K]) => {
        setValues((prev) => ({ ...prev, [key]: value }));
        setErrors((prev) => {
            if (!prev[key]) return prev;
            const next = { ...prev };
            delete next[key];
            return next;
        });
        setFormError('');
    };

    const validate = (): Record<string, string> => {
        const next: Record<string, string> = {};
        const name = values.recipientName.trim();
        if (!name) next.recipientName = 'Recipient name is required.';
        else if (name.length > 120) next.recipientName = 'Recipient name must be at most 120 characters.';

        const phone = values.phone.trim();
        if (!phone) {
            next.phone = 'Phone number is required.';
        } else {
            const cleaned = phone.replace(/[\s-]/g, '');
            const digits = cleaned
                .replace(/^\+91/, '')
                .replace(/^91(?=\d{10}$)/, '')
                .replace(/^0(?=\d{10}$)/, '');
            if (!/^[6-9]\d{9}$/.test(digits)) {
                next.phone = 'Enter a valid 10-digit Indian mobile number.';
            }
        }

        if (!values.line1.trim()) next.line1 = 'Address line 1 is required.';
        if (!values.city.trim()) next.city = 'City is required.';

        const state = values.state.trim();
        if (!state) next.state = 'State is required.';
        else if (!['delhi', 'new delhi'].includes(state.toLowerCase())) {
            next.state = 'We currently deliver only within Delhi (state Delhi or New Delhi).';
        }

        const postalCode = values.postalCode.trim();
        if (!/^\d{6}$/.test(postalCode)) {
            next.postalCode = 'PIN code must be exactly 6 digits.';
        } else if (!postalCode.startsWith('110')) {
            next.postalCode = 'We currently deliver only to Delhi PIN codes starting with 110.';
        }

        return next;
    };

    const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        const nextErrors = validate();
        setErrors(nextErrors);
        if (Object.keys(nextErrors).length > 0) return;

        setFormError('');
        setSaving(true);
        try {
            await onSubmit({
                label: values.label.trim() || null,
                recipientName: values.recipientName.trim(),
                phone: values.phone.trim(),
                line1: values.line1.trim(),
                line2: values.line2.trim() || null,
                city: values.city.trim(),
                state: values.state,
                postalCode: values.postalCode.trim(),
                country: 'IN',
                isDefault: values.isDefault,
            });
        } catch (err) {
            const mapped = getFieldErrors(err);
            if (Object.keys(mapped).length > 0) setErrors(mapped);
            const message =
                err instanceof Error && err.message ? err.message : 'Unable to save the address.';
            setFormError(message);
        } finally {
            setSaving(false);
        }
    };

    return (
        <form onSubmit={handleSubmit} className="space-y-4" noValidate>
            <div className="grid gap-4 sm:grid-cols-2">
                <div>
                    <Label htmlFor="address-label" className="text-xs font-semibold text-foreground/80">
                        Label (optional)
                    </Label>
                    <input
                        id="address-label"
                        type="text"
                        value={values.label}
                        onChange={(e) => setField('label', e.target.value)}
                        placeholder="Home, Office…"
                        className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5')}
                        maxLength={60}
                    />
                </div>
                <div>
                    <Label htmlFor="address-recipient" className="text-xs font-semibold text-foreground/80">
                        Recipient name
                    </Label>
                    <input
                        id="address-recipient"
                        type="text"
                        value={values.recipientName}
                        onChange={(e) => setField('recipientName', e.target.value)}
                        placeholder="Full name"
                        autoComplete="name"
                        className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5')}
                        aria-invalid={Boolean(errors.recipientName)}
                    />
                    {errors.recipientName && (
                        <p className="mt-1 text-xs font-medium text-destructive">{errors.recipientName}</p>
                    )}
                </div>
            </div>

            <div className="grid gap-4 sm:grid-cols-2">
                <div>
                    <Label htmlFor="address-phone" className="text-xs font-semibold text-foreground/80">
                        Phone number
                    </Label>
                    <input
                        id="address-phone"
                        type="tel"
                        value={values.phone}
                        onChange={(e) => setField('phone', e.target.value)}
                        placeholder="+91 98765 43210"
                        autoComplete="tel"
                        className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5')}
                        aria-invalid={Boolean(errors.phone)}
                    />
                    {errors.phone && (
                        <p className="mt-1 text-xs font-medium text-destructive">{errors.phone}</p>
                    )}
                </div>
                <div>
                    <Label htmlFor="address-city" className="text-xs font-semibold text-foreground/80">
                        City
                    </Label>
                    <input
                        id="address-city"
                        type="text"
                        value={values.city}
                        onChange={(e) => setField('city', e.target.value)}
                        placeholder="New Delhi"
                        autoComplete="address-level2"
                        className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5')}
                        aria-invalid={Boolean(errors.city)}
                    />
                    {errors.city && (
                        <p className="mt-1 text-xs font-medium text-destructive">{errors.city}</p>
                    )}
                </div>
            </div>

            <div>
                <Label htmlFor="address-line1" className="text-xs font-semibold text-foreground/80">
                    Address line 1
                </Label>
                <input
                    id="address-line1"
                    type="text"
                    value={values.line1}
                    onChange={(e) => setField('line1', e.target.value)}
                    placeholder="House / flat, building, street"
                    autoComplete="address-line1"
                    className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5')}
                    aria-invalid={Boolean(errors.line1)}
                />
                {errors.line1 && (
                    <p className="mt-1 text-xs font-medium text-destructive">{errors.line1}</p>
                )}
            </div>

            <div>
                <Label htmlFor="address-line2" className="text-xs font-semibold text-foreground/80">
                    Address line 2 (optional)
                </Label>
                <input
                    id="address-line2"
                    type="text"
                    value={values.line2}
                    onChange={(e) => setField('line2', e.target.value)}
                    placeholder="Landmark, area, sector"
                    autoComplete="address-line2"
                    className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5')}
                />
            </div>

            <div className="grid gap-4 sm:grid-cols-2">
                <div>
                    <Label htmlFor="address-state" className="text-xs font-semibold text-foreground/80">
                        State
                    </Label>
                    <Select value={values.state} onValueChange={(value) => setField('state', value)}>
                        <SelectTrigger
                            id="address-state"
                            className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5 text-left')}
                            aria-invalid={Boolean(errors.state)}>
                            <SelectValue placeholder="Select state" />
                        </SelectTrigger>
                        <SelectContent>
                            {DELHI_STATES.map((state) => (
                                <SelectItem key={state} value={state}>
                                    {state}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                    {errors.state && (
                        <p className="mt-1 text-xs font-medium text-destructive">{errors.state}</p>
                    )}
                </div>
                <div>
                    <Label htmlFor="address-postal-code" className="text-xs font-semibold text-foreground/80">
                        PIN code
                    </Label>
                    <input
                        id="address-postal-code"
                        type="text"
                        inputMode="numeric"
                        value={values.postalCode}
                        onChange={(e) =>
                            setField('postalCode', e.target.value.replace(/\D/g, '').slice(0, 6))
                        }
                        placeholder="110001"
                        autoComplete="postal-code"
                        className={cn(ADDRESS_FIELD_CLASS, 'mt-1.5')}
                        aria-invalid={Boolean(errors.postalCode)}
                    />
                    {errors.postalCode && (
                        <p className="mt-1 text-xs font-medium text-destructive">{errors.postalCode}</p>
                    )}
                </div>
            </div>

            <label htmlFor="address-default" className="flex cursor-pointer items-center gap-2.5 text-sm text-foreground">
                <input
                    id="address-default"
                    type="checkbox"
                    checked={values.isDefault}
                    onChange={(e) => setField('isDefault', e.target.checked)}
                    className="h-4 w-4 rounded accent-primary"
                />
                Set as default delivery address
            </label>

            <p className="rounded-xl bg-[#f5efe2] px-3 py-2 text-xs text-muted-foreground">
                We currently deliver only within Delhi: state must be Delhi or New Delhi and the PIN code
                must start with 110.
            </p>

            {(formError || serverError) && (
                <p role="alert" className="text-xs font-semibold text-destructive">
                    {formError || serverError}
                </p>
            )}

            <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
                {onCancel && (
                    <Button type="button" variant="outline" onClick={onCancel} disabled={busy}>
                        Cancel
                    </Button>
                )}
                <Button type="submit" disabled={busy}>
                    {busy ? 'Saving…' : submitLabel}
                </Button>
            </div>
        </form>
    );
}

export default AddressForm;
