'use client';

import { useState } from 'react';
import { CheckCircle2, Send } from 'lucide-react';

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
import { cn } from '@/lib/utils';
import { SectionHeading } from './section-heading';

const FIELD_CLASS =
    'h-12 w-full rounded-xl border border-[#e6d6bc]/80 bg-[#f7f4ed] px-4 text-sm text-foreground ring-offset-background placeholder:text-muted-foreground/85 focus-visible:bg-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2';

const subjects = ['General enquiry', 'Order support', 'Catering & events', 'Feedback', 'Partnership'];

export const ContactForm = () => {
    const [name, setName] = useState('');
    const [email, setEmail] = useState('');
    const [subject, setSubject] = useState('');
    const [message, setMessage] = useState('');
    const [error, setError] = useState('');
    const [submitted, setSubmitted] = useState(false);

    const handleSubmit = (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!name.trim() || !email.trim() || !message.trim()) {
            setError('Please fill in your name, email, and message.');
            return;
        }

        if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) {
            setError('Please enter a valid email address.');
            return;
        }

        setError('');
        setSubmitted(true);
    };

    if (submitted) {
        return (
            <Card className="flex flex-col items-center justify-center gap-3 rounded-[1.75rem] border border-[#eddcc0] bg-white p-8 text-center shadow-[0_36px_80px_-48px_rgba(62,36,16,0.7)] sm:p-10">
                <div className="flex h-12 w-12 items-center justify-center rounded-full bg-emerald-50 text-basil">
                    <CheckCircle2 className="h-6 w-6" />
                </div>
                <h2 className="font-display text-2xl font-bold italic text-basil">Message received</h2>
                <p className="max-w-sm text-sm text-muted-foreground">
                    Thanks for reaching out, {name.trim()}. Our team at Pizzaiolo will get back to you shortly.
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
                        setSubmitted(false);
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
                            onChange={(e) => setName(e.target.value)}
                            placeholder="Your Name"
                            className={FIELD_CLASS}
                            autoComplete="name"
                            required
                        />
                    </div>

                    <div>
                        <Label htmlFor="contact-email" className="sr-only">
                            Email address
                        </Label>
                        <input
                            id="contact-email"
                            type="email"
                            value={email}
                            onChange={(e) => setEmail(e.target.value)}
                            placeholder="Email Address"
                            className={FIELD_CLASS}
                            autoComplete="email"
                            required
                        />
                    </div>
                </div>

                <div className="mt-4">
                    <Label htmlFor="contact-subject" className="sr-only">
                        Subject
                    </Label>
                    <Select value={subject} onValueChange={setSubject}>
                        <SelectTrigger
                            id="contact-subject"
                            className={cn(
                                FIELD_CLASS,
                                'justify-between [&>span[data-placeholder]]:text-muted-foreground/85'
                            )}
                        >
                            <SelectValue placeholder="Subject" />
                        </SelectTrigger>
                        <SelectContent className="rounded-xl border-[#e6d6bc]">
                            {subjects.map((option) => (
                                <SelectItem key={option} value={option} className="rounded-lg">
                                    {option}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                </div>

                <div className="mt-4">
                    <Label htmlFor="contact-message" className="sr-only">
                        Your message
                    </Label>
                    <textarea
                        id="contact-message"
                        rows={5}
                        value={message}
                        onChange={(e) => setMessage(e.target.value)}
                        placeholder="Your Message..."
                        className={cn(FIELD_CLASS, 'h-auto min-h-[140px] resize-y py-3')}
                        required
                    />
                </div>

                {error && (
                    <p role="alert" className="mt-4 text-xs font-medium text-destructive">
                        {error}
                    </p>
                )}

                <Button type="submit" size="lg" className="mt-6 h-12 w-full rounded-full text-base font-bold">
                    <Send className="h-4 w-4" aria-hidden="true" />
                    <span>Send Message</span>
                </Button>
            </form>
        </Card>
    );
};
