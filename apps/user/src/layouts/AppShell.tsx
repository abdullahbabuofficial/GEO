import { useEffect, useState } from 'react';
import { Link, NavLink, Outlet } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import {
  api,
  isAuthMe,
  isOfflineError,
  isServiceUnavailable,
} from '@geo/api-client';
import { APP_NAV, APP_ROUTES } from '@geo/config';
import {
  Button,
  cn,
  Dropdown,
  DropdownContent,
  DropdownItem,
  DropdownTrigger,
  SkipLink,
  useDocumentTitle,
  useTheme,
} from '@geo/ui';
import { SignInRequired } from '../components/SignInRequired';
import { OfflinePage } from '../pages/OfflinePage';

const icons: Record<string, string> = {
  home: '⌂',
  map: '◎',
  devices: '▣',
  places: '◇',
  more: '⋯',
};

function NavItems({ className }: { className?: string }) {
  return (
    <nav className={cn('flex gap-1', className)} aria-label="Primary">
      {APP_NAV.map((item) => (
        <NavLink
          key={item.id}
          to={item.path}
          end={item.path === APP_ROUTES.home}
          className={({ isActive }) =>
            cn(
              'flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 rounded-geo px-2 py-2 text-[11px] font-medium transition lg:flex-row lg:justify-start lg:gap-3 lg:px-3 lg:py-2.5 lg:text-sm',
              isActive
                ? 'bg-accent/15 text-accent'
                : 'text-text-muted hover:bg-surface-elevated hover:text-text',
            )
          }
        >
          <span className="text-base leading-none lg:text-sm" aria-hidden>
            {icons[item.icon] ?? '•'}
          </span>
          <span>{item.label}</span>
        </NavLink>
      ))}
    </nav>
  );
}

function ServiceUnavailableView({ onRetry }: { onRetry: () => void }) {
  useDocumentTitle('Service unavailable');
  return (
    <div className="min-h-full">
      <SkipLink />
      <main id="main-content" className="mx-auto flex w-full max-w-2xl flex-col gap-4 p-6">
        <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">GEO Sentinel</p>
        <h1 className="text-2xl font-semibold tracking-tight text-text">Service unavailable</h1>
        <p role="alert" aria-live="assertive" className="text-sm text-text-muted">
          Service unavailable. Try again shortly.
        </p>
        <div className="pt-1">
          <Button variant="secondary" className="min-h-11" onClick={onRetry}>
            Retry
          </Button>
        </div>
      </main>
    </div>
  );
}

function SessionErrorView({ onRetry }: { onRetry: () => void }) {
  useDocumentTitle('Unable to verify session');
  return (
    <div className="min-h-full">
      <SkipLink />
      <main id="main-content" className="mx-auto flex w-full max-w-2xl flex-col gap-4 p-6">
        <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">GEO Sentinel</p>
        <h1 className="text-2xl font-semibold tracking-tight text-text">
          Unable to verify session
        </h1>
        <p role="alert" aria-live="assertive" className="text-sm text-text-muted">
          Could not verify your session right now. Please try again shortly.
        </p>
        <div className="pt-1">
          <Button variant="secondary" className="min-h-11" onClick={onRetry}>
            Retry
          </Button>
        </div>
      </main>
    </div>
  );
}

export function AppShell() {
  const { theme, setTheme } = useTheme();
  const [isOnline, setIsOnline] = useState(
    typeof navigator === 'undefined' ? true : navigator.onLine,
  );

  useEffect(() => {
    const handleOnline = () => setIsOnline(true);
    const handleOffline = () => setIsOnline(false);
    window.addEventListener('online', handleOnline);
    window.addEventListener('offline', handleOffline);
    return () => {
      window.removeEventListener('online', handleOnline);
      window.removeEventListener('offline', handleOffline);
    };
  }, []);

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });
  // Prefer cached owner data over a later refetch failure (focus/stale invalidation).
  const signedIn = isAuthMe(meQ.data);

  if (!signedIn) {
    if (meQ.isError) {
      if (isServiceUnavailable(meQ.error)) {
        return <ServiceUnavailableView onRetry={() => void meQ.refetch()} />;
      }
      if (isOfflineError(meQ.error) || !isOnline) {
        return <OfflinePage standalone onRetry={() => void meQ.refetch()} />;
      }
      return <SessionErrorView onRetry={() => void meQ.refetch()} />;
    }
    if (!isOnline && !meQ.data) {
      return <OfflinePage standalone onRetry={() => void meQ.refetch()} />;
    }
    if ((meQ.isPending || meQ.isLoading) && !meQ.data) {
      return (
        <main
          id="main-content"
          className="flex min-h-full items-center justify-center p-6 text-sm text-text-muted"
          role="status"
        >
          Checking session…
        </main>
      );
    }
    if (meQ.isSuccess) {
      return <SignInRequired />;
    }
    return (
      <main
        id="main-content"
        className="flex min-h-full items-center justify-center p-6 text-sm text-text-muted"
        role="status"
      >
        Checking session…
      </main>
    );
  }

  return (
    <div className="flex h-full flex-col overflow-hidden lg:flex-row">
      <SkipLink />

      <aside className="hidden w-60 shrink-0 border-r border-border bg-surface/80 p-4 lg:flex lg:flex-col">
        <div className="mb-8">
          <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-accent">GEO</p>
          <p className="text-lg font-semibold text-text">Sentinel</p>
          <p className="mt-1 text-xs text-text-muted">Command center</p>
        </div>
        <NavItems className="flex-col" />
        <div className="mt-auto pt-6">
          <Dropdown>
            <DropdownTrigger asChild>
              <Button variant="ghost" size="sm" className="min-h-11 w-full justify-start">
                Theme: {theme}
              </Button>
            </DropdownTrigger>
            <DropdownContent>
              {(['dark', 'light', 'system'] as const).map((mode) => (
                <DropdownItem key={mode} onSelect={() => setTheme(mode)}>
                  {mode}
                </DropdownItem>
              ))}
            </DropdownContent>
          </Dropdown>
        </div>
      </aside>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="flex shrink-0 items-center justify-between border-b border-border bg-surface/70 px-4 py-2 backdrop-blur lg:hidden">
          <div>
            <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-accent">
              GEO Sentinel
            </p>
          </div>
          <Dropdown>
            <DropdownTrigger asChild>
              <Button variant="ghost" size="sm" className="min-h-11">
                Theme
              </Button>
            </DropdownTrigger>
            <DropdownContent>
              {(['dark', 'light', 'system'] as const).map((mode) => (
                <DropdownItem key={mode} onSelect={() => setTheme(mode)}>
                  {mode}
                </DropdownItem>
              ))}
            </DropdownContent>
          </Dropdown>
        </header>

        {!isOnline ? (
          <div
            role="status"
            aria-live="polite"
            className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-warning/30 bg-warning/10 px-4 py-2 text-xs text-warning"
          >
            <span>You&apos;re offline — showing cached interface only.</span>
            <Link
              to={APP_ROUTES.offline}
              className="font-medium underline underline-offset-2"
            >
              Offline guidance
            </Link>
          </div>
        ) : null}

        <main id="main-content" className="min-h-0 flex-1 overflow-auto">
          <Outlet />
        </main>

        <div className="z-30 shrink-0 border-t border-border bg-surface/95 px-2 pb-[env(safe-area-inset-bottom)] pt-1 backdrop-blur lg:hidden">
          <NavItems />
        </div>
      </div>
    </div>
  );
}
