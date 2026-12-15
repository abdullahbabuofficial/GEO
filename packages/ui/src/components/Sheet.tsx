import * as DialogPrimitive from '@radix-ui/react-dialog';
import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from 'react';
import { cn } from '../lib/cn';

export const Sheet = DialogPrimitive.Root;
export const SheetTrigger = DialogPrimitive.Trigger;
export const SheetClose = DialogPrimitive.Close;
export const SheetPortal = DialogPrimitive.Portal;

export const SheetOverlay = forwardRef<
  ElementRef<typeof DialogPrimitive.Overlay>,
  ComponentPropsWithoutRef<typeof DialogPrimitive.Overlay>
>(({ className, ...props }, ref) => (
  <DialogPrimitive.Overlay
    ref={ref}
    className={cn('fixed inset-0 z-40 bg-black/50 backdrop-blur-[2px]', className)}
    {...props}
  />
));
SheetOverlay.displayName = 'SheetOverlay';

type SheetSide = 'bottom' | 'right' | 'left' | 'top';

const sideClass: Record<SheetSide, string> = {
  bottom: 'inset-x-0 bottom-0 max-h-[85vh] rounded-t-2xl border-t',
  top: 'inset-x-0 top-0 max-h-[85vh] rounded-b-2xl border-b',
  right: 'inset-y-0 right-0 h-full w-[min(100vw,24rem)] border-l',
  left: 'inset-y-0 left-0 h-full w-[min(100vw,24rem)] border-r',
};

export type SheetContentProps = ComponentPropsWithoutRef<typeof DialogPrimitive.Content> & {
  side?: SheetSide;
  hideClose?: boolean;
};

export const SheetContent = forwardRef<
  ElementRef<typeof DialogPrimitive.Content>,
  SheetContentProps
>(({ className, side = 'bottom', hideClose = false, children, ...props }, ref) => (
  <SheetPortal>
    <SheetOverlay />
    <DialogPrimitive.Content
      ref={ref}
      className={cn(
        'fixed z-50 flex flex-col border-border bg-surface shadow-panel',
        sideClass[side],
        className,
      )}
      {...props}
    >
      {side === 'bottom' && (
        <div className="mx-auto mt-3 h-1 w-10 shrink-0 rounded-full bg-text-muted/40" aria-hidden />
      )}
      <div className="overflow-y-auto p-4">
        {!hideClose ? (
          <div className="mb-2 flex items-center justify-end">
            <SheetClose asChild>
              <button
                type="button"
                aria-label="Close"
                className="inline-flex min-h-11 min-w-11 items-center justify-center rounded-geo border border-border bg-surface-elevated px-3 text-sm font-medium text-text transition hover:border-accent"
              >
                Close
              </button>
            </SheetClose>
          </div>
        ) : null}
        {children}
      </div>
    </DialogPrimitive.Content>
  </SheetPortal>
));
SheetContent.displayName = 'SheetContent';

export function SheetTitle({
  className,
  ...props
}: ComponentPropsWithoutRef<typeof DialogPrimitive.Title>) {
  return (
    <DialogPrimitive.Title
      className={cn('text-base font-semibold text-text', className)}
      {...props}
    />
  );
}

export function SheetDescription({
  className,
  ...props
}: ComponentPropsWithoutRef<typeof DialogPrimitive.Description>) {
  return (
    <DialogPrimitive.Description
      className={cn('text-sm text-text-muted', className)}
      {...props}
    />
  );
}
