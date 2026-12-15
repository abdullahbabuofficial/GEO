import type { ReactNode } from 'react';
import { cn } from '../lib/cn';

export type PartialBannerProps = {
  title?: string;
  description?: string;
  children?: ReactNode;
  className?: string;
};

export function PartialBanner({
  title = 'Partial data',
  description = 'Some sources are unavailable. Showing what we have.',
  children,
  className,
}: PartialBannerProps) {
  return (
    <div
      className={cn(
        'flex flex-col gap-1 rounded-geo border border-warning/35 bg-warning/10 px-4 py-3 text-sm',
        className,
      )}
      role="status"
    >
      <p className="font-medium text-warning">{title}</p>
      <p className="text-text-muted">{description}</p>
      {children}
    </div>
  );
}
