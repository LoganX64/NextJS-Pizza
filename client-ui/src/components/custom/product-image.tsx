import Image from 'next/image';
import { CakeSlice, CupSoda, Pizza, UtensilsCrossed } from 'lucide-react';

import { cn } from '@/lib/utils';

type ProductImageProps = {
    src?: string;
    alt: string;
    size: number;
    className?: string;
    icon?: 'pizza' | 'beverage' | 'side' | 'dessert';
};

export const ProductImage = ({ src, alt, size, className, icon = 'pizza' }: ProductImageProps) => {
    if (!src) {
        const Icon =
            icon === 'beverage'
                ? CupSoda
                : icon === 'side'
                  ? UtensilsCrossed
                  : icon === 'dessert'
                    ? CakeSlice
                    : Pizza;

        return (
            <div
                className={cn(
                    'flex items-center justify-center rounded-full bg-cream text-primary/40',
                    className
                )}
                style={{ width: size, height: size }}
            >
                <Icon style={{ width: size * 0.45, height: size * 0.45 }} />
            </div>
        );
    }

    const isExternal = /^https?:\/\//i.test(src);

    return (
        <Image
            src={src}
            alt={alt}
            width={size}
            height={size}
            unoptimized={isExternal}
            style={{ width: size, height: size }}
            className={cn('object-contain', className)}
        />
    );
};
