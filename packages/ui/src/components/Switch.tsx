import * as SwitchPrimitive from '@radix-ui/react-switch';
import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from 'react';
import { cn } from '../lib/cn';

export const Switch = forwardRef<
  ElementRef<typeof SwitchPrimitive.Root>,
  ComponentPropsWithoutRef<typeof SwitchPrimitive.Root>
>(({ className, ...props }, ref) => (
  <SwitchPrimitive.Root
    ref={ref}
    className={cn(
      'group peer inline-flex min-h-11 min-w-11 shrink-0 cursor-pointer items-center justify-center rounded-geo py-2.5',
      'disabled:cursor-not-allowed disabled:opacity-50',
      className,
    )}
    {...props}
  >
    <span
      className={cn(
        'inline-flex h-6 w-11 shrink-0 items-center rounded-full border border-border bg-surface transition',
        'group-data-[state=checked]:border-accent group-data-[state=checked]:bg-[color-mix(in_srgb,var(--accent)_20%,transparent)]',
      )}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          'pointer-events-none block h-5 w-5 translate-x-0.5 rounded-full bg-text-muted shadow transition',
          'data-[state=checked]:translate-x-5 data-[state=checked]:bg-accent',
        )}
      />
    </span>
  </SwitchPrimitive.Root>
));
Switch.displayName = 'Switch';
