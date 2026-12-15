import * as ToastPrimitive from '@radix-ui/react-toast';
import {
  createContext,
  forwardRef,
  useCallback,
  useContext,
  useMemo,
  useState,
  type ComponentPropsWithoutRef,
  type ElementRef,
  type ReactNode,
} from 'react';
import { cn } from '../lib/cn';

export const ToastProvider = ToastPrimitive.Provider;
export const ToastViewport = forwardRef<
  ElementRef<typeof ToastPrimitive.Viewport>,
  ComponentPropsWithoutRef<typeof ToastPrimitive.Viewport>
>(({ className, ...props }, ref) => (
  <ToastPrimitive.Viewport
    ref={ref}
    className={cn(
      'fixed bottom-4 right-4 z-[100] flex max-h-screen w-[min(100vw-2rem,22rem)] flex-col gap-2 outline-none',
      className,
    )}
    {...props}
  />
));
ToastViewport.displayName = 'ToastViewport';

export const Toast = forwardRef<
  ElementRef<typeof ToastPrimitive.Root>,
  ComponentPropsWithoutRef<typeof ToastPrimitive.Root> & {
    tone?: 'default' | 'success' | 'warning' | 'critical';
  }
>(({ className, tone = 'default', ...props }, ref) => {
  const toneClass =
    tone === 'success'
      ? 'border-success/40'
      : tone === 'warning'
        ? 'border-warning/40'
        : tone === 'critical'
          ? 'border-critical/40'
          : 'border-border';
  return (
    <ToastPrimitive.Root
      ref={ref}
      className={cn(
        'rounded-geo border bg-surface-elevated p-3 text-sm text-text shadow-panel',
        toneClass,
        className,
      )}
      {...props}
    />
  );
});
Toast.displayName = 'Toast';

export const ToastTitle = forwardRef<
  ElementRef<typeof ToastPrimitive.Title>,
  ComponentPropsWithoutRef<typeof ToastPrimitive.Title>
>(({ className, ...props }, ref) => (
  <ToastPrimitive.Title
    ref={ref}
    className={cn('font-medium text-text', className)}
    {...props}
  />
));
ToastTitle.displayName = 'ToastTitle';

export const ToastDescription = forwardRef<
  ElementRef<typeof ToastPrimitive.Description>,
  ComponentPropsWithoutRef<typeof ToastPrimitive.Description>
>(({ className, ...props }, ref) => (
  <ToastPrimitive.Description
    ref={ref}
    className={cn('mt-1 text-text-muted', className)}
    {...props}
  />
));
ToastDescription.displayName = 'ToastDescription';

export const ToastClose = ToastPrimitive.Close;
export const ToastAction = ToastPrimitive.Action;

type ToastItem = {
  id: string;
  title: string;
  description?: string;
  tone?: 'default' | 'success' | 'warning' | 'critical';
};

type ToastApi = {
  push: (toast: Omit<ToastItem, 'id'>) => void;
};

const ToastApiContext = createContext<ToastApi | null>(null);

export function ToastHost({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);

  const push = useCallback((toast: Omit<ToastItem, 'id'>) => {
    const id = crypto.randomUUID();
    setItems((prev) => [...prev, { ...toast, id }]);
  }, []);

  const api = useMemo(() => ({ push }), [push]);

  return (
    <ToastApiContext.Provider value={api}>
      <ToastProvider swipeDirection="right">
        {children}
        {items.map((item) => (
          <Toast
            key={item.id}
            tone={item.tone}
            open
            onOpenChange={(open) => {
              if (!open) setItems((prev) => prev.filter((t) => t.id !== item.id));
            }}
          >
            <ToastTitle>{item.title}</ToastTitle>
            {item.description ? <ToastDescription>{item.description}</ToastDescription> : null}
          </Toast>
        ))}
        <ToastViewport />
      </ToastProvider>
    </ToastApiContext.Provider>
  );
}

export function useToast(): ToastApi {
  const ctx = useContext(ToastApiContext);
  if (!ctx) throw new Error('useToast must be used within ToastHost');
  return ctx;
}
