import type { Metadata } from 'next';

import { LoginForm } from './components/login-form';

export const metadata: Metadata = {
    title: 'Login',
    description: 'Sign in to your Pizzaiolo account.',
    robots: {
        index: false,
        follow: true,
    },
};

export default function LoginPage() {
    return (
        <section className="flex min-h-[calc(100vh-14rem)] items-center bg-background py-12 sm:py-16">
            <div className="container">
                <LoginForm />
            </div>
        </section>
    );
}
