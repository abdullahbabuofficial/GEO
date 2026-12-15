import type { ReactNode } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import { StateSwitcher, StateView } from '@geo/ui';
import { useViewState } from '../hooks/useViewState';

export function DemoPage({
  title,
  description,
  children,
  emptyTitle,
  emptyDescription,
}: {
  title: string;
  description?: string;
  children: ReactNode;
  emptyTitle?: string;
  emptyDescription?: string;
}) {
  const { state, setState } = useViewState();
  const reduce = useReducedMotion();

  return (
    <div className="relative mx-auto flex min-h-full w-full max-w-xl flex-col gap-4 p-6">
      <motion.header
        initial={reduce ? false : { opacity: 0, y: 10 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.4 }}
      >
        <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-accent">GEO Sentinel</p>
        <h1 className="mt-2 text-3xl font-semibold tracking-tight text-text">{title}</h1>
        {description ? <p className="mt-2 text-sm text-text-muted">{description}</p> : null}
      </motion.header>

      <StateView
        state={state}
        emptyProps={{
          title: emptyTitle ?? 'Nothing to show',
          description: emptyDescription ?? 'This surface has no content yet.',
        }}
        errorProps={{
          onRetry: () => setState('active'),
        }}
        partialProps={{
          description: 'Some identity checks are still pending.',
        }}
      >
        {children}
      </StateView>

      <StateSwitcher value={state} onChange={setState} className="bottom-4" />
    </div>
  );
}
