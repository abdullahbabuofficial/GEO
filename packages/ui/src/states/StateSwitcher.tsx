import { VIEW_STATES, type ViewState } from './StateView';
import { cn } from '../lib/cn';

export type StateSwitcherProps = {
  value: ViewState;
  onChange: (state: ViewState) => void;
  className?: string;
};

/** Dev/demo control to exercise five UI states. Sync with ?state= query in apps. */
export function StateSwitcher({ value, onChange, className }: StateSwitcherProps) {
  return (
    <div
      className={cn(
        'fixed bottom-20 right-3 z-[60] flex flex-col gap-1 rounded-geo border border-border bg-surface/95 p-2 shadow-float backdrop-blur lg:bottom-4',
        className,
      )}
      role="group"
      aria-label="Demo view state"
    >
      <span className="px-1 text-[10px] uppercase tracking-wider text-text-muted">State</span>
      {VIEW_STATES.map((s) => (
        <button
          key={s}
          type="button"
          onClick={() => onChange(s)}
          className={cn(
            'rounded-md px-2 py-1 text-left text-xs capitalize transition',
            value === s
              ? 'bg-accent/20 text-accent'
              : 'text-text-muted hover:bg-surface-elevated hover:text-text',
          )}
        >
          {s}
        </button>
      ))}
    </div>
  );
}
