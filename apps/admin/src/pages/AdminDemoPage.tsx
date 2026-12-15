import type { ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import { StateSwitcher, StateView, useDocumentTitle, type ViewState } from '@geo/ui';
import { useViewState } from '../hooks/useViewState';

export function AdminDemoPage({
  title,
  description,
  headerActions,
  children,
  derivedState,
  onRetry,
  emptyTitle,
  emptyDescription,
  emptyActionLabel,
  onEmptyAction,
  partialDescription,
  errorTitle,
  errorDescription,
  hideSwitcher,
}: {
  title: string;
  description?: string;
  headerActions?: ReactNode;
  children: ReactNode;
  derivedState?: ViewState;
  onRetry?: () => void;
  emptyTitle?: string;
  emptyDescription?: string;
  emptyActionLabel?: string;
  onEmptyAction?: () => void;
  partialDescription?: string;
  errorTitle?: string;
  errorDescription?: string;
  hideSwitcher?: boolean;
}) {
  useDocumentTitle(title);
  const { state: urlState, setState } = useViewState();
  const [params] = useSearchParams();
  const hasOverride = params.has('state');
  const state = hasOverride ? urlState : (derivedState ?? urlState);

  return (
    <div className="relative mx-auto flex w-full max-w-5xl flex-col gap-4 p-4 sm:p-6">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-critical">Administration</p>
          <h1 className="mt-1 text-2xl font-semibold text-text">{title}</h1>
          {description ? <p className="mt-1 text-sm text-text-muted">{description}</p> : null}
        </div>
        {headerActions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{headerActions}</div> : null}
      </header>
      <StateView
        state={state}
        emptyProps={{
          title: emptyTitle ?? `No ${title.toLowerCase()} data`,
          description: emptyDescription ?? 'Nothing to show yet.',
          actionLabel: emptyActionLabel,
          onAction: onEmptyAction,
        }}
        errorProps={{
          title: errorTitle,
          description: errorDescription ?? 'Could not load this view. Try again shortly.',
          onRetry: onRetry ?? (() => setState('active' as ViewState)),
        }}
        partialProps={{
          description: partialDescription ?? 'Partial status — some dependencies are unavailable.',
        }}
        loadingProps={{ rows: 4, label: `Loading ${title}` }}
      >
        {children}
      </StateView>
      {hideSwitcher || !(hasOverride || params.get('demo') === '1') ? null : (
        <StateSwitcher value={state} onChange={setState} />
      )}
    </div>
  );
}
