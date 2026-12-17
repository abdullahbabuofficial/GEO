import type { ReactNode } from 'react';
import { Link, useLocation, useSearchParams } from 'react-router-dom';
import { motion, useReducedMotion } from 'framer-motion';
import { PUBLIC_ROUTES } from '@geo/config';
import {
  Button,
  Dropdown,
  DropdownContent,
  DropdownItem,
  DropdownTrigger,
  SkipLink,
  StateSwitcher,
  StateView,
  useDocumentTitle,
  useTheme,
  type ThemeMode,
  type ViewState,
} from '@geo/ui';
import { useViewState } from '../hooks/useViewState';

const THEME_MODES: readonly ThemeMode[] = ['dark', 'light', 'system'];

function ThemeDropdown() {
  const { theme, setTheme } = useTheme();

  return (
    <Dropdown>
      <DropdownTrigger asChild>
        <Button
          variant="ghost"
          size="md"
          className="min-h-11 shrink-0 px-3 text-xs sm:text-sm"
          aria-label={`Theme: ${theme}`}
        >
          <span>Theme</span>
          <span
            className="geo-mono text-[11px] uppercase text-text-muted"
            aria-hidden="true"
          >
            ▾
          </span>
        </Button>
      </DropdownTrigger>
      <DropdownContent align="end">
        {THEME_MODES.map((mode) => {
          const selected = theme === mode;
          return (
            <DropdownItem
              key={mode}
              onSelect={() => setTheme(mode)}
              className="min-h-11 justify-between gap-4 capitalize"
            >
              <span>{mode}</span>
              {selected ? (
                <span aria-hidden="true" className="text-accent">
                  ✓
                </span>
              ) : null}
              {selected ? <span className="sr-only"> (current)</span> : null}
            </DropdownItem>
          );
        })}
      </DropdownContent>
    </Dropdown>
  );
}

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
  const location = useLocation();
  const state = params.has('state') ? urlState : (derivedState ?? urlState);
  const { reducedMotion } = useTheme();
  const systemReduced = useReducedMotion();
  const reduce = reducedMotion || Boolean(systemReduced);
  const showHomeLink = location.pathname !== PUBLIC_ROUTES.home;

  useDocumentTitle(title);

  return (
    <div className="relative flex min-h-full w-full flex-col">
      <SkipLink href="#main-content" />

      <header className="mx-auto flex w-full max-w-4xl shrink-0 items-center justify-between gap-2 px-4 pt-4 sm:px-6 md:px-8">
        <div>
          {showHomeLink ? (
            <Link
              to={PUBLIC_ROUTES.home}
              className="inline-flex min-h-11 items-center rounded-geo px-2 text-xs font-medium text-text-muted transition hover:bg-surface hover:text-text"
            >
              ← Home
            </Link>
          ) : null}
        </div>
        <ThemeDropdown />
      </header>

      <main
        id="main-content"
        tabIndex={-1}
        aria-busy={state === 'loading' || undefined}
        className="relative mx-auto my-auto flex w-full max-w-4xl flex-col gap-6 px-4 py-6 sm:px-6 md:px-8 focus:outline-none"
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
