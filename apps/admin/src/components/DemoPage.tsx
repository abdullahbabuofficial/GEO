import type { ReactNode } from 'react';
import { useSearchParams } from 'react-router-dom';
import { StateSwitcher, StateView, useDocumentTitle } from '@geo/ui';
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
  useDocumentTitle(title);
  const { state, setState } = useViewState();
  const [params] = useSearchParams();
  const showSwitcher = params.has('state') || params.get('demo') === '1';

  return (
    <div className="relative mx-auto flex w-full max-w-5xl flex-col gap-4 p-4 sm:p-6">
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
      {showSwitcher ? <StateSwitcher value={state} onChange={setState} className="bottom-4" /> : null}
    </div>
  );
}
