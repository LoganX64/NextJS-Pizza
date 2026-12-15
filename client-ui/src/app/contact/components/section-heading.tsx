import { cn } from '@/lib/utils';

export function BrushUnderline({ className }: { className?: string }) {
    return (
        <svg
            aria-hidden="true"
            viewBox="0 0 210 14"
            fill="none"
            preserveAspectRatio="none"
            className={cn('mt-1.5 h-2.5 w-32 sm:w-40', className)}
        >
            <path d="M2 6C56 10 112 10 154 6" stroke="#2f7d4f" strokeWidth="4.5" strokeLinecap="round" />
            <path d="M138 9C162 10 186 9 208 6" stroke="#b11a12" strokeWidth="4" strokeLinecap="round" />
        </svg>
    );
}

export function SectionHeading({
    children,
    className,
    underlineClassName,
}: {
    children: React.ReactNode;
    className?: string;
    underlineClassName?: string;
}) {
    return (
        <div className={cn('w-fit', className)}>
            <h2 className="font-display text-[1.75rem] font-bold italic leading-tight tracking-tight text-basil sm:text-4xl">
                {children}
            </h2>
            <BrushUnderline className={underlineClassName} />
        </div>
    );
}
