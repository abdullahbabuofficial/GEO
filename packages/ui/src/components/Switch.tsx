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
      'group peer relative inline-flex h-11 w-11 shrink-0 cursor-pointer items-center rounded-full',
      'disabled:cursor-not-allowed disabled:opacity-50',
      className,
    )}
    {...props}
  >
    <span
      aria-hidden
      className={cn(
        'pointer-events-none absolute inset-x-0 top-1/2 h-6 -translate-y-1/2 rounded-full border border-border bg-surface transition-colors',
        'group-data-[state=checked]:bg-accent/30',
      )}
    />
    <SwitchPrimitive.Thumb
      className={cn(
        'pointer-events-none relative z-10 block h-5 w-5 translate-x-0.5 rounded-full bg-text-muted shadow transition',
        'data-[state=checked]:translate-x-[1.35rem] data-[state=checked]:bg-accent',
      )}
    />
  </SwitchPrimitive.Root>
));
Switch.displayName = 'Switch';
