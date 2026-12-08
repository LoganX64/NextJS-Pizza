import { cn } from '@/lib/utils';

type DietaryBadgeProps = {
    isVeg?: boolean;
    className?: string;
};

/** Displays a Veg or Non-Veg indicator pill when dietary info is available. */
export const DietaryBadge = ({ isVeg, className }: DietaryBadgeProps) => {
    if (isVeg === undefined) return null;

    return (
        <span
            className={cn(
                'inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-semibold',
                isVeg ? 'bg-emerald-50 text-emerald-700' : 'bg-rose-50 text-rose-700',
                className
            )}>
            <span
                aria-hidden="true"
                className={cn(
                    'flex h-3 w-3 items-center justify-center rounded-[3px] border',
                    isVeg ? 'border-emerald-600' : 'border-rose-600'
                )}>
                <span
                    className={cn(
                        'h-1.5 w-1.5 rounded-full',
                        isVeg ? 'bg-emerald-600' : 'bg-rose-600'
                    )}
                />
            </span>
            {isVeg ? 'Veg' : 'Non-Veg'}
        </span>
    );
};
