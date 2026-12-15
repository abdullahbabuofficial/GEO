import { cn } from '../lib/cn';

export type LoadingSkeletonProps = {
  className?: string;
  rows?: number;
  label?: string;
};

export function LoadingSkeleton({ className, rows = 4, label = 'Loading' }: LoadingSkeletonProps) {
  return (
    <div
      className={cn('flex w-full flex-col gap-3', className)}
      role="status"
      aria-live="polite"
      aria-label={label}
    >
      {Array.from({ length: rows }).map((_, i) => (
        <div
          key={i}
          className={cn(
            'h-3 animate-pulse rounded-md bg-surface-elevated',
            i === 0 && 'h-8 w-2/3',
            i === rows - 1 && 'w-1/2',
          )}
        />
      ))}
      <span className="sr-only">{label}</span>
    </div>
  );
}
