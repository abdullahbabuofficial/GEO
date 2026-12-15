import { cn } from '../lib/cn';
import { Button } from '../components/Button';

export type ErrorStateProps = {
  title?: string;
  description?: string;
  onRetry?: () => void;
  secondaryActionLabel?: string;
  onSecondaryAction?: () => void;
  className?: string;
};

export function ErrorState({
  title = 'Something went wrong',
  description = 'We could not load this view. Try again in a moment.',
  onRetry,
  secondaryActionLabel,
  onSecondaryAction,
  className,
}: ErrorStateProps) {
  const hasSecondaryAction = Boolean(secondaryActionLabel && onSecondaryAction);
  const hasActions = Boolean(onRetry || hasSecondaryAction);

  return (
    <div
      className={cn(
        'flex flex-col items-start gap-3 rounded-geo border border-critical/30 bg-critical/10 p-6',
        className,
      )}
      role="alert"
    >
      <div>
        <h2 className="text-base font-semibold text-critical">{title}</h2>
        <p className="mt-1 max-w-md text-sm text-text-muted">{description}</p>
      </div>
      {hasActions ? (
        <div className="flex flex-wrap items-center gap-2">
          {hasSecondaryAction ? (
            <Button variant="primary" size="md" onClick={onSecondaryAction}>
              {secondaryActionLabel}
            </Button>
          ) : null}
          {onRetry ? (
            <Button variant="danger" size="md" onClick={onRetry}>
              Retry
            </Button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
