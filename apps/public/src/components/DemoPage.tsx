import type { ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import { motion, useReducedMotion } from 'framer-motion';
import {
  SkipLink,
  StateSwitcher,
  StateView,
  useDocumentTitle,
  type ViewState,
} from '@geo/ui';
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
  errorTitle,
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
  errorTitle?: string;
  errorDescription?: string;
}) {
  const { state: urlState, setState } = useViewState();
  const [params] = useSearchParams();
  const state = params.has('state') ? urlState : (derivedState ?? urlState);
  const reduce = useReducedMotion();

  useDocumentTitle(title);

  return (
    <div className="relative flex min-h-full w-full flex-col">
      <SkipLink href="#main-content" />

      <main
        id="main-content"
        tabIndex={-1}
        aria-busy={state === 'loading' || undefined}
        className="relative mx-auto my-auto flex w-full max-w-4xl flex-col gap-6 px-4 py-8 sm:px-6 md:px-8"
      >
        <motion.header
          initial={reduce ? false : { opacity: 0, y: 10 }}
          animate={{ opacity: 1, y: 0 }}
          transition={{ duration: 0.4 }}
        >
          <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-accent">
            GEO Sentinel
          </p>
          <h1 className="mt-2 text-3xl font-semibold tracking-tight text-text">{title}</h1>
          {description ? (
            <p className="mt-2 max-w-2xl text-sm text-text-muted">{description}</p>
          ) : null}
        </motion.header>

        <StateView
          state={state}
          loadingProps={{ rows: 4, label: `Loading ${title}` }}
          emptyProps={{
            title: emptyTitle ?? 'Nothing to show',
            description: emptyDescription ?? 'This surface has no content yet.',
          }}
          errorProps={{
            title: errorTitle,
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
      </main>
    </div>
  );
}
