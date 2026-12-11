import Image from 'next/image';

import { cn } from '@/lib/utils';

type LogoProps = {
    className?: string;
    priority?: boolean;
};

const Logo = ({ className, priority = false }: LogoProps) => {
    return (
        <Image
            src="/logo/Pizzaiolo_%20Fired%20with%20Tradition.png"
            alt="Pizzaiolo — Crafted with Passion, Baked with Tradition"
            width={1536}
            height={1024}
            priority={priority}
            sizes="(min-width: 640px) 84px, 72px"
            className={cn('h-11 w-auto object-contain sm:h-12', className)}
        />
    );
};

export default Logo;
