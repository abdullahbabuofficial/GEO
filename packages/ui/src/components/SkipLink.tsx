import type { AnchorHTMLAttributes } from 'react';
import { cn } from '../lib/cn';

export type SkipLinkProps = Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href'> & {
  href?: string;
  label?: string;
};

export function SkipLink({
  href = '#main-content',
  label = 'Skip to content',
  className,
  children,
  ...props
}: SkipLinkProps) {
  return (
    <a
      href={href}
      className={cn(
        'sr-only focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-[100]',
        'focus:inline-flex focus:min-h-11 focus:items-center focus:rounded-geo',
        'focus:bg-accent focus:px-4 focus:py-2 focus:text-sm focus:font-semibold focus:text-on-accent focus:shadow-float',
        className,
      )}
      {...props}
    >
      {children ?? label}
    </a>
  );
}
