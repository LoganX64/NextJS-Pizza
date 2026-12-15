import { cn } from '@/lib/utils';

export function BrushUnderline({ className }: { className?: string }) {
    return (
        <svg
            aria-hidden="true"
            viewBox="0 0 200 8"
            fill="none"
            preserveAspectRatio="none"
            className={cn('mt-1.5 h-1.5 w-28 sm:w-36', className)}
        >
            <path d="M2 4 Q52 2.5 102 4" stroke="#2f7d4f" strokeWidth="3.5" strokeLinecap="round" />
            <path d="M102 4 Q150 5.5 198 4" stroke="#b11a12" strokeWidth="3.5" strokeLinecap="round" />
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
