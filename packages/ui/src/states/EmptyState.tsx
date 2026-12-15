import type { ReactNode } from 'react';
import { cn } from '../lib/cn';
import { Button } from '../components/Button';

export type EmptyStateProps = {
  title?: string;
  description?: string;
  actionLabel?: string;
  onAction?: () => void;
  icon?: ReactNode;
  className?: string;
};

export function EmptyState({
  title = 'Nothing here yet',
  description = 'When data arrives, it will appear in this view.',
  actionLabel,
  onAction,
  icon,
  className,
}: EmptyStateProps) {
  return (
    <div
      className={cn(
        'flex flex-col items-start gap-3 rounded-geo border border-dashed border-border bg-surface/60 p-6',
        className,
      )}
    >
      {icon ? <div className="text-accent">{icon}</div> : null}
      <div>
        <h2 className="text-base font-semibold text-text">{title}</h2>
        <p className="mt-1 max-w-md text-sm text-text-muted">{description}</p>
      </div>
      {actionLabel && onAction ? (
        <Button variant="secondary" size="md" onClick={onAction}>
          {actionLabel}
        </Button>
      ) : null}
    </div>
  );
}
