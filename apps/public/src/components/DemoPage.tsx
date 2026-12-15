import type { ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import { motion, useReducedMotion } from 'framer-motion';
import { StateSwitcher, StateView, type ViewState } from '@geo/ui';
import { useViewState } from '../hooks/useViewState';

export function DemoPage({
  title,
  description,
  children,
  emptyTitle,
  emptyDescription,
  derivedState,
  onRetry,
  hideSwitcher,
  errorDescription,
}: {
  title: string;
  description?: string;
  children: ReactNode;
  emptyTitle?: string;
  emptyDescription?: string;
  derivedState?: ViewState;
  onRetry?: () => void;
  hideSwitcher?: boolean;
  errorDescription?: string;
}) {
  const { state: urlState, setState } = useViewState();
  const [params] = useSearchParams();
  const state = params.has('state') ? urlState : (derivedState ?? urlState);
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
          description: errorDescription,
          onRetry: onRetry ?? (() => setState('active')),
        }}
        partialProps={{
          description: 'Some identity checks are still pending.',
        }}
      >
        {children}
      </StateView>

      {hideSwitcher || !(params.has('state') || params.get('demo') === '1') ? null : (
        <StateSwitcher value={state} onChange={setState} className="bottom-4" />
      )}
    </div>
  );
}
