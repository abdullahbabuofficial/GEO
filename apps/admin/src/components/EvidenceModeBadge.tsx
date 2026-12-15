import { cn } from '@geo/ui';

export function EvidenceModeBadge({
  simulated,
  compact = false,
  className,
}: {
  simulated: boolean;
  compact?: boolean;
  className?: string;
}) {
  return (
    <span
      className={cn(
        'geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md border font-medium leading-tight',
        compact ? 'px-1.5 py-0.5 text-[10px]' : 'px-2 py-0.5 text-xs',
        simulated
          ? 'border-warning/40 bg-warning/15 text-warning'
          : 'border-accent/40 bg-accent/10 text-accent',
        className,
      )}
    >
      {simulated ? 'Simulated' : 'Provider'}
    </span>
  );
}
