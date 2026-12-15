import * as DialogPrimitive from '@radix-ui/react-dialog';
import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from 'react';
import { cn } from '../lib/cn';
import { Button } from './Button';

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
};

export const SheetContent = forwardRef<
  ElementRef<typeof DialogPrimitive.Content>,
  SheetContentProps
>(({ className, side = 'bottom', children, ...props }, ref) => (
  <SheetPortal>
    <SheetOverlay />
    <DialogPrimitive.Content
      ref={ref}
      className={cn(
        'fixed z-50 border-border bg-surface shadow-panel outline-none',
        sideClass[side],
        className,
      )}
      {...props}
    >
      <div className="sticky top-0 z-10 grid grid-cols-[1fr_auto_1fr] items-center gap-2 bg-surface px-4 pt-3">
        <span />
        {side === 'bottom' ? (
          <div className="h-1 w-10 rounded-full bg-text-muted/40" aria-hidden />
        ) : (
          <span />
        )}
        <DialogPrimitive.Close asChild>
          <Button variant="secondary" size="sm" className="min-h-11 justify-self-end">
            Close
          </Button>
        </DialogPrimitive.Close>
      </div>
      <div className="p-4 pt-3">{children}</div>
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
