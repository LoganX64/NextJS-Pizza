import { cn } from '@/lib/utils';

export function BrushUnderline({ className }: { className?: string }) {
    return (
        <svg
            aria-hidden="true"
            viewBox="0 0 210 16"
            fill="none"
            preserveAspectRatio="none"
            className={cn('mt-2 h-3.5 w-40 sm:w-52', className)}
        >
            <path d="M2 6C56 13 130 14 184 7" stroke="#2f7d4f" strokeWidth="6" strokeLinecap="round" />
            <path d="M156 13C170 14 187 13 208 10" stroke="#b11a12" strokeWidth="5" strokeLinecap="round" />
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
