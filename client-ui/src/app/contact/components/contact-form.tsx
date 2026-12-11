'use client';

import { useState } from 'react';
import { CheckCircle2, Send } from 'lucide-react';

import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/card';
import { Label } from '@/components/ui/label';

const INPUT_CLASS =
    'w-full rounded-lg border border-input bg-white px-3.5 py-2.5 text-sm text-foreground ring-offset-background placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2';

export const ContactForm = () => {
    const [name, setName] = useState('');
    const [email, setEmail] = useState('');
    const [message, setMessage] = useState('');
    const [error, setError] = useState('');
    const [submitted, setSubmitted] = useState(false);

    const handleSubmit = (event: React.FormEvent<HTMLFormElement>) => {
        event.preventDefault();

        if (!name.trim() || !email.trim() || !message.trim()) {
            setError('Please fill in your name, email, and message.');
            return;
        }

        setError('');
        setSubmitted(true);
    };

    if (submitted) {
        return (
            <Card className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-border bg-white p-8 text-center shadow-sm sm:p-10">
                <div className="flex h-12 w-12 items-center justify-center rounded-full bg-emerald-50 text-basil">
                    <CheckCircle2 className="h-6 w-6" />
                </div>
                <h2 className="text-xl font-bold text-foreground">Message received</h2>
                <p className="max-w-sm text-sm text-muted-foreground">
                    Thanks for reaching out, {name.trim()}. Our team at Pizzaiolo will get back to you shortly.
                </p>
                <Button
                    type="button"
                    variant="outline"
                    className="mt-2 rounded-full"
                    onClick={() => {
                        setName('');
                        setEmail('');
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
        <Card className="rounded-2xl border border-border bg-white p-6 shadow-sm sm:p-8">
            <h2 className="text-xl font-bold text-foreground">Send us a message</h2>
            <p className="mt-1 text-sm text-muted-foreground">
                Questions about an order, catering, or feedback? We&apos;d love to hear from you.
            </p>

            <form onSubmit={handleSubmit} className="mt-6 space-y-4" noValidate>
                <div className="space-y-1.5">
                    <Label htmlFor="contact-name">Full name</Label>
                    <input
                        id="contact-name"
                        type="text"
                        value={name}
                        onChange={(e) => setName(e.target.value)}
                        placeholder="Your name"
                        className={INPUT_CLASS}
                        required
                    />
                </div>

                <div className="space-y-1.5">
                    <Label htmlFor="contact-email">Email address</Label>
                    <input
                        id="contact-email"
                        type="email"
                        value={email}
                        onChange={(e) => setEmail(e.target.value)}
                        placeholder="you@example.com"
                        className={INPUT_CLASS}
                        required
                    />
                </div>

                <div className="space-y-1.5">
                    <Label htmlFor="contact-message">Message</Label>
                    <textarea
                        id="contact-message"
                        rows={4}
                        value={message}
                        onChange={(e) => setMessage(e.target.value)}
                        placeholder="How can we help?"
                        className={INPUT_CLASS}
                        required
                    />
                </div>

                {error && <p className="text-xs font-medium text-destructive">{error}</p>}

                <Button type="submit" size="lg" className="w-full rounded-full font-bold sm:w-auto sm:px-8">
                    <Send className="h-4 w-4" />
                    <span>Send message</span>
                </Button>
            </form>
        </Card>
    );
};
