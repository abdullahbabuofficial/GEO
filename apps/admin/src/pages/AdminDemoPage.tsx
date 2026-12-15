import type { ReactNode } from 'react';
import { StateSwitcher, StateView, type ViewState } from '@geo/ui';
import { useViewState } from '../hooks/useViewState';

export function AdminDemoPage({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  children: ReactNode;
}) {
  const { state, setState } = useViewState();
  return (
    <div className="relative mx-auto flex w-full max-w-5xl flex-col gap-4 p-4">
      <header>
        <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-critical">Administration</p>
        <h1 className="mt-1 text-2xl font-semibold text-text">{title}</h1>
        {description ? <p className="mt-1 text-sm text-text-muted">{description}</p> : null}
      </header>
      <StateView
        state={state}
        emptyProps={{ title: `No ${title.toLowerCase()} data`, description: 'Nothing to show yet.' }}
        errorProps={{ description: 'Admin API unreachable.', onRetry: () => setState('active' as ViewState) }}
        partialProps={{ description: 'Partial metrics — some dependencies degraded.' }}
        loadingProps={{ rows: 4, label: `Loading ${title}` }}
      >
        {children}
      </StateView>
      <StateSwitcher value={state} onChange={setState} />
    </div>
  );
}
