import { Slot } from '@radix-ui/react-slot';
import { forwardRef, type ButtonHTMLAttributes } from 'react';
import { cn } from '../lib/cn';

export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'outline';
export type ButtonSize = 'sm' | 'md' | 'lg' | 'icon';

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
  asChild?: boolean;
};

const variantClass: Record<ButtonVariant, string> = {
  primary:
    'bg-accent text-on-accent hover:opacity-95 shadow-float disabled:opacity-50',
  secondary:
    'bg-surface-elevated text-text border border-border hover:border-accent/40 disabled:opacity-50',
  ghost: 'bg-transparent text-text-muted hover:bg-surface-elevated hover:text-text',
  danger: 'bg-critical/15 text-critical border border-critical/30 hover:bg-critical/25',
  outline:
    'bg-transparent text-text border border-border hover:border-accent/50 hover:text-accent',
};

const sizeClass: Record<ButtonSize, string> = {
  sm: 'min-h-8 h-8 px-3 text-xs gap-1.5',
  md: 'min-h-11 h-11 px-4 text-sm gap-2',
  lg: 'min-h-12 h-12 px-5 text-base gap-2',
  icon: 'h-11 w-11 min-h-11 min-w-11 p-0',
};

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant = 'primary', size = 'md', asChild = false, type, ...props }, ref) => {
    const Comp = asChild ? Slot : 'button';
    return (
      <Comp
        ref={ref}
        type={asChild ? undefined : (type ?? 'button')}
        className={cn(
          'inline-flex items-center justify-center rounded-geo font-medium transition',
          'disabled:pointer-events-none',
          variantClass[variant],
          sizeClass[size],
          className,
        )}
        {...props}
      />
    );
  },
);
Button.displayName = 'Button';
