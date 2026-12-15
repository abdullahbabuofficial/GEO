import type { ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import { motion, useReducedMotion } from 'framer-motion';
import {
  StateSwitcher,
  StateView,
  useDocumentTitle,
  useTheme,
  type ViewState,
} from '@geo/ui';
import { useViewState } from '../hooks/useViewState';

export type DemoPageProps = {
  title: string;
  description?: string;
  children: ReactNode;
  emptyTitle?: string;
  emptyDescription?: string;
  emptyActionLabel?: string;
  onEmptyAction?: () => void;
  /** Optional full-column empty layout rendered when the resolved view state is `empty`. */
  emptyContent?: ReactNode;
  errorDescription?: string;
  partialDescription?: string;
  /** Query-derived five-state; URL `?state=` still overrides for design QA. */
  derivedState?: ViewState;
  onRetry?: () => void;
  hideSwitcher?: boolean;
};

export function DemoPage({
  title,
  description,
  children,
  emptyTitle,
  emptyDescription,
  emptyActionLabel,
  onEmptyAction,
  emptyContent,
  errorDescription,
  partialDescription,
  derivedState,
  onRetry,
  hideSwitcher,
}: DemoPageProps) {
  useDocumentTitle(title);
  const { state: urlState, setState } = useViewState();
  const [params] = useSearchParams();
  const hasOverride = params.has('state');
  const state = hasOverride ? urlState : (derivedState ?? urlState);
  const { reducedMotion } = useTheme();
  const systemReduced = useReducedMotion();
  const reduce = reducedMotion || Boolean(systemReduced);

  return (
    <div className="relative mx-auto flex w-full max-w-5xl flex-col gap-4 p-4 pb-24 lg:pb-6">
      <motion.header
        initial={reduce ? false : { opacity: 0, y: 8 }}
        animate={{ opacity: 1, y: 0 }}
        transition={{ duration: 0.35 }}
      >
        <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">GEO Sentinel</p>
        <h1 className="mt-1 text-2xl font-semibold tracking-tight text-text">{title}</h1>
        {description ? <p className="mt-1 text-sm text-text-muted">{description}</p> : null}
      </motion.header>

      {state === 'empty' && emptyContent ? (
        emptyContent
      ) : (
        <StateView
          state={state}
          emptyProps={{
            className: 'w-full p-6 lg:p-8',
            title: emptyTitle ?? `No ${title.toLowerCase()} yet`,
            description: emptyDescription ?? 'Enroll a device or create a place to populate this view.',
            actionLabel: emptyActionLabel,
            onAction: onEmptyAction,
          }}
          errorProps={{
            description: errorDescription ?? 'Upstream telemetry is unreachable.',
            onRetry: onRetry ?? (() => setState('active' as ViewState)),
          }}
          partialProps={{
            description:
              partialDescription ?? 'Carrier evidence delayed. Showing browser-reported fixes only.',
          }}
          loadingProps={{ rows: 5, label: `Loading ${title}` }}
        >
          {children}
        </StateView>
      )}

      {/* Design-QA only: reveal with ?state= or ?demo=1 */}
      {hideSwitcher || !(hasOverride || params.get('demo') === '1') ? null : (
        <StateSwitcher value={state} onChange={setState} />
      )}
    </div>
  );
}
