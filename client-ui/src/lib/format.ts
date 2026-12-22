import type { OpeningHour } from './api/types';

/** Formats integer paise as Indian rupees (₹ = paise / 100). */
export function formatPaise(paise: number): string {
    const safe = Number.isFinite(paise) ? paise : 0;
    const hasFraction = Math.abs(safe) % 100 !== 0;
    return `₹${(safe / 100).toLocaleString('en-IN', {
        minimumFractionDigits: hasFraction ? 2 : 0,
        maximumFractionDigits: 2,
    })}`;
}

/** Formats an ISO timestamp in the restaurant timezone (default Asia/Kolkata). */
export function formatDateTime(
    value?: string | null,
    options: { timeZone?: string; withTime?: boolean } = {}
): string {
    if (!value) return '';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '';
    const { timeZone = 'Asia/Kolkata', withTime = true } = options;
    return new Intl.DateTimeFormat('en-IN', {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
        ...(withTime ? { hour: 'numeric', minute: '2-digit' } : {}),
        timeZone,
    }).format(date);
}

/** Formats an ISO timestamp as a short clock time (e.g. 12:55 pm). */
export function formatTime(value?: string | null, timeZone = 'Asia/Kolkata'): string {
    if (!value) return '';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '';
    return new Intl.DateTimeFormat('en-IN', {
        hour: 'numeric',
        minute: '2-digit',
        timeZone,
    }).format(date);
}

/** Converts "HH:MM" 24-hour time to a friendly 12-hour label. */
export function formatClockTime(value?: string | null): string {
    if (!value) return '';
    const match = /^(\d{1,2}):(\d{2})/.exec(value.trim());
    if (!match) return value;
    const hours = Number(match[1]);
    const minutes = match[2];
    const suffix = hours >= 12 ? 'PM' : 'AM';
    const hour12 = hours % 12 === 0 ? 12 : hours % 12;
    return `${hour12}:${minutes} ${suffix}`;
}

const DAY_ORDER = [1, 2, 3, 4, 5, 6, 0];
const DAY_LABELS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

function hourLabel(hour: OpeningHour): string {
    if (hour.isClosed) return 'Closed';
    return `${formatClockTime(hour.opensAt)} – ${formatClockTime(hour.closesAt)}`;
}

/**
 * Groups consecutive days with the same schedule into readable rows
 * (e.g. "Monday – Thursday: 11:00 AM – 11:00 PM").
 */
export function groupOpeningHours(hours: OpeningHour[]): { label: string; value: string }[] {
    const byDay = new Map(hours.map((hour) => [hour.dayOfWeek, hour]));
    const ordered = DAY_ORDER.map((day) => byDay.get(day)).filter(
        (hour): hour is OpeningHour => hour !== undefined
    );

    const groups: { days: string[]; value: string }[] = [];
    for (const hour of ordered) {
        const label = hour.dayLabel?.trim() || DAY_LABELS[hour.dayOfWeek] || '';
        const value = hourLabel(hour);
        const last = groups[groups.length - 1];
        if (last && last.value === value) {
            last.days.push(label);
        } else {
            groups.push({ days: [label], value });
        }
    }

    return groups.map(({ days, value }) => ({
        label: days.length > 1 ? `${days[0]} – ${days[days.length - 1]}` : days[0],
        value,
    }));
}

/** Formats all opening hours as per-day rows (Monday first). */
export function listOpeningHours(hours: OpeningHour[]): { label: string; value: string }[] {
    const byDay = new Map(hours.map((hour) => [hour.dayOfWeek, hour]));
    return DAY_ORDER.map((day) => byDay.get(day))
        .filter((hour): hour is OpeningHour => hour !== undefined)
        .map((hour) => ({
            label: hour.dayLabel?.trim() || DAY_LABELS[hour.dayOfWeek] || '',
            value: hourLabel(hour),
        }));
}

export function getInitials(name?: string | null): string {
    const trimmed = name?.trim();
    if (!trimmed) return 'U';
    const parts = trimmed.split(/\s+/).slice(0, 2);
    return parts.map((part) => part[0]?.toUpperCase() ?? '').join('') || 'U';
}

export function createUuid(): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
        return crypto.randomUUID();
    }
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (char) => {
        const random = (Math.random() * 16) | 0;
        const value = char === 'x' ? random : (random & 0x3) | 0x8;
        return value.toString(16);
    });
}
