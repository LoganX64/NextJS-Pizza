import { ApiError } from './api/client';

export function isApiError(error: unknown): error is ApiError {
    return error instanceof ApiError;
}

export function isApiErrorCode(error: unknown, ...codes: string[]): boolean {
    return isApiError(error) && codes.includes(error.code);
}

export function isApiErrorStatus(error: unknown, ...statuses: number[]): boolean {
    return isApiError(error) && statuses.includes(error.status);
}

/** Returns a user-friendly message for an ApiError or generic Error. */
export function getErrorMessage(
    error: unknown,
    fallback = 'Something went wrong. Please try again.'
): string {
    if (error instanceof ApiError) {
        if (error.status === 429) {
            return error.message || 'Too many attempts. Please wait a moment and try again.';
        }
        return error.message || fallback;
    }
    if (error instanceof Error && error.message) {
        return error.message;
    }
    return fallback;
}

/** Maps VALIDATION_ERROR details[{field, issue}] to inline form errors. */
export function getFieldErrors(error: unknown): Record<string, string> {
    if (!(error instanceof ApiError) || !Array.isArray(error.details)) return {};
    const errors: Record<string, string> = {};
    for (const detail of error.details) {
        if (!detail.field) continue;
        if (!errors[detail.field]) {
            errors[detail.field] = detail.issue || 'Invalid value';
        }
    }
    return errors;
}
