/** Viewport breakpoints aligned with Tailwind defaults used across GEO apps. */

export const BREAKPOINTS = {
  sm: 640,
  md: 768,
  lg: 1024,
  xl: 1280,
  '2xl': 1536,
} as const;

export type Breakpoint = keyof typeof BREAKPOINTS;

/** Desktop shell (sidebar) kicks in at `lg`. Mobile bottom nav below that. */
export const SHELL_BREAKPOINT: Breakpoint = 'lg';

export function mediaQuery(bp: Breakpoint, type: 'min' | 'max' = 'min'): string {
  const px = BREAKPOINTS[bp];
  if (type === 'max') {
    return `(max-width: ${px - 1}px)`;
  }
  return `(min-width: ${px}px)`;
}
