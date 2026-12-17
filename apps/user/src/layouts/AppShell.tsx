import { useEffect, useState } from 'react';
import { Link, Outlet, useLocation } from 'react-router-dom';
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
  type ThemeMode,
} from '@geo/ui';
import { SignInRequired } from '../components/SignInRequired';
import { OfflinePage } from '../pages/OfflinePage';

const THEME_MODES: readonly ThemeMode[] = ['dark', 'light', 'system'];

const icons: Record<string, string> = {
  home: '⌂',
  map: '◎',
  devices: '▣',
  places: '◇',
  more: '⋯',
};

const DESKTOP_NAV_GROUPS = [
  {
    label: 'Workspace',
    items: [
      { id: 'home', label: 'Home', path: APP_ROUTES.home },
      { id: 'map', label: 'Map', path: APP_ROUTES.map },
      { id: 'devices', label: 'Devices', path: APP_ROUTES.devices },
      { id: 'places', label: 'Places', path: APP_ROUTES.places },
    ],
  },
  {
    label: 'Activity',
    items: [
      { id: 'alerts', label: 'Alerts', path: APP_ROUTES.alerts },
      { id: 'trips', label: 'Trips', path: APP_ROUTES.trips },
      { id: 'trust', label: 'Location trust', path: APP_ROUTES.trust },
    ],
  },
  {
    label: 'Account',
    items: [
      { id: 'notifications', label: 'Notifications', path: APP_ROUTES.notifications },
      { id: 'privacy', label: 'Privacy', path: APP_ROUTES.privacy },
      { id: 'security', label: 'Security', path: APP_ROUTES.security },
      { id: 'settings', label: 'Settings', path: APP_ROUTES.settings },
    ],
  },
] as const;

const MOBILE_MORE_PREFIXES: readonly string[] = [
  APP_ROUTES.more,
  APP_ROUTES.alerts,
  APP_ROUTES.trust,
  APP_ROUTES.trips,
  APP_ROUTES.notifications,
  APP_ROUTES.settings,
  APP_ROUTES.privacy,
  APP_ROUTES.security,
  APP_ROUTES.offline,
];

function normalizePath(path: string): string {
  return path.replace(/\/+$/, '') || '/';
}

function matchesPrefix(current: string, prefix: string): boolean {
  const target = normalizePath(prefix);
  return current === target || current.startsWith(`${target}/`);
}

function isNavActive(pathname: string, itemPath: string): boolean {
  const current = normalizePath(pathname);
  const target = normalizePath(itemPath);
  if (target === normalizePath(APP_ROUTES.home)) {
    return current === target;
  }
  if (target === normalizePath(APP_ROUTES.devices)) {
    return (
      matchesPrefix(current, APP_ROUTES.devices) ||
      matchesPrefix(current, APP_ROUTES.enroll)
    );
  }
  if (target === normalizePath(APP_ROUTES.more)) {
    return (
      matchesPrefix(current, APP_ROUTES.more) ||
      matchesPrefix(current, APP_ROUTES.offline)
    );
  }
  return matchesPrefix(current, target);
}

function isMobileNavActive(pathname: string, itemId: string, itemPath: string): boolean {
  const current = normalizePath(pathname);
  if (itemId === 'home') {
    return current === normalizePath(APP_ROUTES.home);
  }
  if (itemId === 'devices') {
    return (
      matchesPrefix(current, APP_ROUTES.devices) ||
      matchesPrefix(current, APP_ROUTES.enroll)
    );
  }
  if (itemId === 'more') {
    return MOBILE_MORE_PREFIXES.some((prefix) => matchesPrefix(current, prefix));
  }
  return matchesPrefix(current, itemPath);
}

function ThemeDropdown({ compact = false }: { compact?: boolean }) {
  const { theme, setTheme } = useTheme();

  return (
    <Dropdown>
      <DropdownTrigger asChild>
        <Button
          variant="ghost"
          size="md"
          className={cn(
            'min-h-11',
            compact ? 'shrink-0 px-3 text-xs sm:text-sm' : 'w-full justify-between px-3',
          )}
          aria-label={`Theme: ${theme}`}
        >
          <span>{compact ? 'Theme' : `Theme: ${theme}`}</span>
          {compact ? null : (
            <span className="geo-mono text-[11px] uppercase text-text-muted" aria-hidden="true">
              ▾
            </span>
          )}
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

function DesktopNav({ pathname }: { pathname: string }) {
  return (
    <nav
      aria-label="Primary"
      className="mt-2 min-h-0 flex-1 space-y-4 overflow-y-auto pr-1"
    >
      {DESKTOP_NAV_GROUPS.map((group) => (
        <div key={group.label}>
          <p className="geo-mono px-3 pb-1 text-[10px] uppercase tracking-[0.18em] text-text-muted">
            {group.label}
          </p>
          <div className="flex flex-col gap-0.5">
            {group.items.map((item) => {
              const active = isNavActive(pathname, item.path);
              return (
                <Link
                  key={item.id}
                  to={item.path}
                  aria-current={active ? 'page' : undefined}
                  className={cn(
                    'flex min-h-11 items-center rounded-geo px-3 py-2 text-sm transition',
                    active
                      ? 'bg-accent/15 font-semibold text-accent'
                      : 'font-medium text-text-muted hover:bg-surface-elevated hover:text-text',
                  )}
                >
                  {item.label}
                </Link>
              );
            })}
          </div>
        </div>
      ))}
    </nav>
  );
}

function MobileNav({ pathname }: { pathname: string }) {
  return (
    <nav className="flex gap-1" aria-label="Primary">
      {APP_NAV.map((item) => {
        const active = isMobileNavActive(pathname, item.id, item.path);
        return (
          <Link
            key={item.id}
            to={item.path}
            aria-current={active ? 'page' : undefined}
            className={cn(
              'flex min-h-11 flex-1 flex-col items-center justify-center gap-0.5 rounded-geo px-2 py-2 text-[11px] transition',
              active
                ? 'bg-accent/15 font-semibold text-accent'
                : 'font-medium text-text-muted hover:bg-surface-elevated hover:text-text',
            )}
          >
            <span className="text-base leading-none" aria-hidden="true">
              {icons[item.icon] ?? '•'}
            </span>
            <span>{item.label}</span>
          </Link>
        );
      })}
    </nav>
  );
}

function CheckingSessionView() {
  return (
    <div className="flex min-h-full flex-col">
      <SkipLink />
      <main
        id="main-content"
        tabIndex={-1}
        aria-busy="true"
        className="flex flex-1 items-center justify-center p-6 text-sm text-text-muted focus:outline-none"
      >
        <h1 className="sr-only">Checking session</h1>
        <p role="status" aria-live="polite">
          Checking session…
        </p>
      </main>
    </div>
  );
}

function ServiceUnavailableView({ onRetry }: { onRetry: () => void }) {
  useDocumentTitle('Service unavailable');
  return (
    <div className="flex min-h-full flex-col">
      <SkipLink />
      <main
        id="main-content"
        tabIndex={-1}
        className="flex flex-1 items-center justify-center p-4 sm:p-6 focus:outline-none"
      >
        <div className="flex w-full max-w-md flex-col gap-4 rounded-geo border border-border bg-surface p-6 shadow-panel">
          <div>
            <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">
              GEO Sentinel
            </p>
            <h1 className="mt-2 text-2xl font-semibold tracking-tight text-text">
              Service unavailable
            </h1>
          </div>
          <p role="alert" aria-live="assertive" className="text-sm text-text-muted">
            Service unavailable. Try again shortly.
          </p>
          <div className="pt-1">
            <Button variant="secondary" className="min-h-11" onClick={onRetry}>
              Retry
            </Button>
          </div>
        </div>
      </main>
    </div>
  );
}

function SessionErrorView({ onRetry }: { onRetry: () => void }) {
  useDocumentTitle('Unable to verify session');
  return (
    <div className="flex min-h-full flex-col">
      <SkipLink />
      <main
        id="main-content"
        tabIndex={-1}
        className="flex flex-1 items-center justify-center p-4 sm:p-6 focus:outline-none"
      >
        <div className="flex w-full max-w-md flex-col gap-4 rounded-geo border border-border bg-surface p-6 shadow-panel">
          <div>
            <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">
              GEO Sentinel
            </p>
            <h1 className="mt-2 text-2xl font-semibold tracking-tight text-text">
              Unable to verify session
            </h1>
          </div>
          <p role="alert" aria-live="assertive" className="text-sm text-text-muted">
            Could not verify your session right now. Please try again shortly.
          </p>
          <div className="pt-1">
            <Button variant="secondary" className="min-h-11" onClick={onRetry}>
              Retry
            </Button>
          </div>
        </div>
      </main>
    </div>
  );
}

export function AppShell() {
  const location = useLocation();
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
      return <CheckingSessionView />;
    }
    if (meQ.isSuccess) {
      return <SignInRequired />;
    }
    return <CheckingSessionView />;
  }

  return (
    <div className="flex h-full flex-col overflow-hidden lg:flex-row">
      <SkipLink />

      <aside className="hidden w-64 shrink-0 border-r border-border bg-surface/95 p-4 lg:flex lg:flex-col">
        <div className="mb-4 shrink-0">
          <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-accent">GEO</p>
          <p className="text-lg font-semibold text-text">Sentinel</p>
          <p className="mt-1 text-xs text-text-muted">Command center</p>
        </div>

        <DesktopNav pathname={location.pathname} />

        <div className="mt-4 shrink-0 border-t border-border pt-3">
          <ThemeDropdown />
        </div>
      </aside>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="flex shrink-0 items-center justify-between border-b border-border bg-surface/95 px-4 py-2 backdrop-blur lg:hidden">
          <div>
            <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-accent">
              GEO Sentinel
            </p>
          </div>
          <ThemeDropdown compact />
        </header>

        {!isOnline ? (
          <div
            role="status"
            aria-live="polite"
            className="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-warning/30 bg-warning/10 px-4 py-1 text-xs text-warning"
          >
            <span className="py-1">You&apos;re offline — showing cached interface only.</span>
            <Link
              to={APP_ROUTES.offline}
              className="inline-flex min-h-11 items-center px-2 font-medium underline underline-offset-2"
            >
              Offline guidance
            </Link>
          </div>
        ) : null}

        <main
          id="main-content"
          tabIndex={-1}
          className="min-h-0 flex-1 overflow-auto focus:outline-none"
        >
          <Outlet />
        </main>

        <div className="z-30 shrink-0 border-t border-border bg-surface/95 px-2 pb-[env(safe-area-inset-bottom)] pt-1 backdrop-blur lg:hidden">
          <MobileNav pathname={location.pathname} />
        </div>
      </div>
    </div>
  );
}
