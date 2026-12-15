import type { ReactNode } from 'react';
import { StateSwitcher, StateView } from '@geo/ui';
import { useViewState } from '../hooks/useViewState';

export function DemoPage({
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
    <div className="relative flex flex-col gap-4 p-6">
      <header>
        <p className="geo-mono text-[10px] uppercase tracking-[0.2em] text-critical">Admin</p>
        <h1 className="mt-1 text-2xl font-semibold text-text">{title}</h1>
        {description ? <p className="mt-1 text-sm text-text-muted">{description}</p> : null}
      </header>
      <StateView
        state={state}
        errorProps={{ onRetry: () => setState('active') }}
        emptyProps={{ title: `No ${title.toLowerCase()} records` }}
        partialProps={{ description: 'Audit stream lagging behind live sessions.' }}
      >
        {children}
      </StateView>
      <StateSwitcher value={state} onChange={setState} className="bottom-4" />
    </div>
  );
}
