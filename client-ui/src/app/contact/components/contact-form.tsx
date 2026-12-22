'use client';

import { useState } from 'react';
import { CheckCircle2, Loader2, Send } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Label } from '@/components/ui/label';
import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
} from '@/components/ui/select';
import { useSiteConfig } from '@/components/providers/site-config-provider';
import { endpoints } from '@/lib/api';
import type { ContactSubject } from '@/lib/api/types';
import { getErrorMessage, getFieldErrors, isApiErrorStatus } from '@/lib/errors';
import { cn } from '@/lib/utils';
import { SectionHeading } from './section-heading';

const FIELD_CLASS =
    'h-12 w-full rounded-xl border border-[#e6d6bc]/80 bg-[#f7f4ed] px-4 text-sm text-foreground ring-offset-background placeholder:text-muted-foreground/85 focus-visible:bg-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2';

const SUBJECTS: ContactSubject[] = [
    'General enquiry',
    'Order support',
    'Catering & events',
    'Feedback',
    'Partnership',
];

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export const ContactForm = () => {
    const { config } = useSiteConfig();
    const restaurantName = config.restaurant.name || 'Pizzaiolo';

    const [name, setName] = useState('');
    const [email, setEmail] = useState('');
    const [subject, setSubject] = useState<ContactSubject | ''>('');
    const [message, setMessage] = useState('');
    const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
    const [error, setError] = useState('');
    const [submitting, setSubmitting] = useState(false);
    const [submittedName, setSubmittedName] = useState<string | null>(null);

    const clearFieldError = (field: string) => {
        setFieldErrors((prev) => {
            if (!prev[field]) return prev;
            const next = { ...prev };
            delete next[field];
            return next;
        });
    };

    const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        if (submitting) return;

        const trimmedName = name.trim();
        const trimmedEmail = email.trim();
        const trimmedMessage = message.trim();

        const nextErrors: Record<string, string> = {};
        if (!trimmedName) nextErrors.name = 'Please enter your name.';
        else if (trimmedName.length > 120) {
            nextErrors.name = 'Name must be at most 120 characters.';
        }
        if (!trimmedEmail) nextErrors.email = 'Please enter your email address.';
        else if (!EMAIL_PATTERN.test(trimmedEmail)) {
            nextErrors.email = 'Please enter a valid email address.';
        }
        if (!subject) nextErrors.subject = 'Please choose a subject.';
        if (!trimmedMessage) nextErrors.message = 'Please enter your message.';
        else if (trimmedMessage.length > 5000) {
            nextErrors.message = 'Message must be at most 5000 characters.';
        }

        setFieldErrors(nextErrors);
        setError('');
        if (Object.keys(nextErrors).length > 0) return;

        setSubmitting(true);
        try {
            await endpoints.contact.submit({
                name: trimmedName,
                email: trimmedEmail,
                subject: subject as ContactSubject,
                message: trimmedMessage,
            });
            setSubmittedName(trimmedName);
        } catch (err) {
            const mapped = getFieldErrors(err);
            if (Object.keys(mapped).length > 0) {
                setFieldErrors(mapped);
            } else if (isApiErrorStatus(err, 429)) {
                setError(
                    getErrorMessage(
                        err,
                        'Too many messages sent. Please wait a moment and try again.'
                    )
                );
            } else {
                setError(getErrorMessage(err, 'Unable to send your message. Please try again.'));
            }
        } finally {
            setSubmitting(false);
        }
    };

    if (submittedName !== null) {
        return (
            <Card className="flex flex-col items-center justify-center gap-3 rounded-[1.75rem] border border-[#eddcc0] bg-white p-8 text-center shadow-[0_36px_80px_-48px_rgba(62,36,16,0.7)] sm:p-10">
                <div className="flex h-12 w-12 items-center justify-center rounded-full bg-emerald-50 text-basil">
                    <CheckCircle2 className="h-6 w-6" />
                </div>
                <h2 className="font-display text-2xl font-bold italic text-basil">Message received</h2>
                <p className="max-w-sm text-sm text-muted-foreground">
                    Thanks for reaching out, {submittedName}. Our team at {restaurantName} will get
                    back to you shortly.
                </p>
                <Button
                    type="button"
                    variant="outline"
                    className="mt-2"
                    onClick={() => {
                        setName('');
                        setEmail('');
                        setSubject('');
                        setMessage('');
                        setFieldErrors({});
                        setError('');
                        setSubmittedName(null);
                    }}
                >
                    Send another message
                </Button>
            </Card>
        );
    }

    return (
        <Card
            id="contact-form"
            className="scroll-mt-28 rounded-[1.75rem] border border-[#e7d5b5]/80 bg-[#fffdf9] p-5 shadow-[0_36px_80px_-48px_rgba(62,36,16,0.7)] sm:p-7 lg:p-9"
        >
            <SectionHeading>Send Us a Message</SectionHeading>
            <p className="mt-4 text-sm text-foreground/70 sm:text-base">
                Have a question or special request? Drop us a message!
            </p>

            <form onSubmit={handleSubmit} className="mt-6" noValidate>
                <div className="grid gap-4 sm:grid-cols-2">
                    <div>
                        <Label htmlFor="contact-name" className="sr-only">
                            Your name
                        </Label>
                        <input
                            id="contact-name"
                            type="text"
                            value={name}
                            onChange={(e) => {
                                setName(e.target.value);
                                clearFieldError('name');
                            }}
                            placeholder="Your Name"
                            className={cn(
                                FIELD_CLASS,
                                fieldErrors.name && 'border-destructive focus-visible:ring-destructive'
                            )}
                            autoComplete="name"
                            maxLength={120}
                            aria-invalid={Boolean(fieldErrors.name)}
                        />
                        {fieldErrors.name && (
                            <p className="mt-1.5 text-xs font-medium text-destructive">
                                {fieldErrors.name}
                            </p>
                        )}
                    </div>

                    <div>
                        <Label htmlFor="contact-email" className="sr-only">
                            Email address
                        </Label>
                        <input
                            id="contact-email"
                            type="email"
                            value={email}
                            onChange={(e) => {
                                setEmail(e.target.value);
                                clearFieldError('email');
                            }}
                            placeholder="Email Address"
                            className={cn(
                                FIELD_CLASS,
                                fieldErrors.email &&
                                    'border-destructive focus-visible:ring-destructive'
                            )}
                            autoComplete="email"
                            aria-invalid={Boolean(fieldErrors.email)}
                        />
                        {fieldErrors.email && (
                            <p className="mt-1.5 text-xs font-medium text-destructive">
                                {fieldErrors.email}
                            </p>
                        )}
                    </div>
                </div>

                <div className="mt-4">
                    <Label htmlFor="contact-subject" className="sr-only">
                        Subject
                    </Label>
                    <Select
                        value={subject}
                        onValueChange={(value) => {
                            setSubject(value as ContactSubject);
                            clearFieldError('subject');
                        }}
                    >
                        <SelectTrigger
                            id="contact-subject"
                            aria-invalid={Boolean(fieldErrors.subject)}
                            className={cn(
                                FIELD_CLASS,
                                'justify-between [&>span[data-placeholder]]:text-muted-foreground/85',
                                fieldErrors.subject && 'border-destructive'
                            )}
                        >
                            <SelectValue placeholder="Subject" />
                        </SelectTrigger>
                        <SelectContent className="rounded-xl border-[#e6d6bc]">
                            {SUBJECTS.map((option) => (
                                <SelectItem key={option} value={option} className="rounded-lg">
                                    {option}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                    {fieldErrors.subject && (
                        <p className="mt-1.5 text-xs font-medium text-destructive">
                            {fieldErrors.subject}
                        </p>
                    )}
                </div>

                <div className="mt-4">
                    <Label htmlFor="contact-message" className="sr-only">
                        Your message
                    </Label>
                    <textarea
                        id="contact-message"
                        rows={5}
                        value={message}
                        onChange={(e) => {
                            setMessage(e.target.value);
                            clearFieldError('message');
                        }}
                        placeholder="Your Message..."
                        className={cn(
                            FIELD_CLASS,
                            'h-auto min-h-[140px] resize-y py-3',
                            fieldErrors.message && 'border-destructive focus-visible:ring-destructive'
                        )}
                        maxLength={5000}
                        aria-invalid={Boolean(fieldErrors.message)}
                    />
                    <div className="mt-1.5 flex items-start justify-between gap-3">
                        {fieldErrors.message ? (
                            <p className="text-xs font-medium text-destructive">
                                {fieldErrors.message}
                            </p>
                        ) : (
                            <span />
                        )}
                        <p className="shrink-0 text-[11px] text-muted-foreground">
                            {message.length}/5000
                        </p>
                    </div>
                </div>

                {error && (
                    <p
                        role="alert"
                        className="mt-4 rounded-xl border border-destructive/30 bg-red-50/60 px-3 py-2 text-xs font-medium text-destructive"
                    >
                        {error}
                    </p>
                )}

                <Button
                    type="submit"
                    size="lg"
                    disabled={submitting}
                    className="mt-6 h-12 w-full rounded-full text-base font-bold"
                >
                    {submitting ? (
                        <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                    ) : (
                        <Send className="h-4 w-4" aria-hidden="true" />
                    )}
                    <span>{submitting ? 'Sending…' : 'Send Message'}</span>
                </Button>
            </form>
        </Card>
    );
};
