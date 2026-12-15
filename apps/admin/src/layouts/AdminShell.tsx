import { useEffect, useState, type ReactNode } from 'react';
import { Link, Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  isApiClientError,
  isAuthBarrierError,
  isAuthMe,
  isOfflineError,
  isServiceUnavailable,
  isSetupCompleted,
  type AuthMeResult,
} from '@geo/api-client';
import {
  ADMIN_LIVE_NAV,
  ADMIN_ROUTES,
  resolvePublicLoginURL,
  resolvePublicRecoveryURL,
  resolvePublicSetupURL,
  resolveUserAppURL,
} from '@geo/config';
import {
  Button,
  cn,
  Dropdown,
  DropdownContent,
  DropdownItem,
  DropdownTrigger,
  LoadingSkeleton,
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetTitle,
  SkipLink,
  useDocumentTitle,
  useTheme,
  type ThemeMode,
} from '@geo/ui';
import { useAdminStore } from '../store/adminStore';

const THEME_MODES: readonly ThemeMode[] = ['dark', 'light', 'system'];

const NAV_GROUPS = [
  { label: 'Monitoring', ids: ['overview', 'health', 'metrics', 'audit'] as const },
  { label: 'Carrier & Ops', ids: ['carriers', 'subscriptions', 'events'] as const },
  { label: 'System', ids: ['backups', 'config'] as const },
] as const;

type AdminNavItem = (typeof ADMIN_LIVE_NAV)[number];

const NAV_BY_ID = new Map<string, AdminNavItem>(ADMIN_LIVE_NAV.map((item) => [item.id, item]));

const GROUPED_ADMIN_NAV = NAV_GROUPS.map((group) => ({
  label: group.label,
  items: group.ids
    .map((id) => NAV_BY_ID.get(id))
    .filter((item): item is AdminNavItem => item !== undefined),
}));

function normalizePath(path: string): string {
  const trimmed = path.replace(/\/+$/, '');
  return trimmed === '' ? '/' : trimmed;
}

function isNavItemActive(pathname: string, itemPath: string): boolean {
  const current = normalizePath(pathname);
  const target = normalizePath(itemPath);
  if (target === normalizePath(ADMIN_ROUTES.home)) {
    return current === target;
  }
  return current === target || current.startsWith(`${target}/`);
}

function readServerStepUp(data: AuthMeResult | undefined): boolean {
  if (!data) return false;
  if (isAuthMe(data)) return data.step_up_active === true;
  return (data as { step_up_active?: unknown }).step_up_active === true;
}

function formatStepUpStatus(
  expiresAt: string | null,
  nowMs: number,
): { label: string; tone: 'success' | 'warning' } {
  if (!expiresAt) {
    return { label: 'Step-up verified', tone: 'success' };
  }
  const expiresMs = Date.parse(expiresAt);
  if (Number.isNaN(expiresMs)) {
    return { label: 'Step-up verified', tone: 'success' };
  }
  const remainingMs = expiresMs - nowMs;
  if (remainingMs <= 0) {
    return { label: 'Step-up expired', tone: 'warning' };
  }
  const remainingMin = Math.max(1, Math.ceil(remainingMs / 60_000));
  return {
    label: `Step-up active · ${remainingMin}m left`,
    tone: remainingMin <= 3 ? 'warning' : 'success',
  };
}

function StepUpStatusPill({
  status,
  className,
}: {
  status: { label: string; tone: 'success' | 'warning' };
  className?: string;
}) {
  return (
    <div
      className={cn(
        'inline-flex items-center gap-2 rounded-geo border px-2.5 py-1 text-xs font-medium',
        status.tone === 'warning'
          ? 'border-warning/35 bg-warning/10 text-warning'
          : 'border-success/30 bg-success/10 text-success',
        className,
      )}
    >
      <span
        className={cn(
          'h-1.5 w-1.5 shrink-0 rounded-full',
          status.tone === 'warning' ? 'bg-warning' : 'bg-success',
        )}
        aria-hidden="true"
      />
      <span>{status.label}</span>
    </div>
  );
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
              className="justify-between gap-4 capitalize"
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

function GroupedAdminNav({
  pathname,
  ariaLabel,
  onNavigate,
  className,
}: {
  pathname: string;
  ariaLabel: string;
  onNavigate?: () => void;
  className?: string;
}) {
  return (
    <nav className={cn('space-y-4', className)} aria-label={ariaLabel}>
      {GROUPED_ADMIN_NAV.map((group) => (
        <div key={group.label}>
          <p className="geo-mono px-3 pb-1 text-[10px] uppercase tracking-[0.18em] text-text-muted">
            {group.label}
          </p>
          <div className="flex flex-col gap-0.5">
            {group.items.map((item) => {
              const active = isNavItemActive(pathname, item.path);
              return (
                <Link
                  key={item.id}
                  to={item.path}
                  aria-current={active ? 'page' : undefined}
                  onClick={onNavigate}
                  className={cn(
                    'flex min-h-11 items-center rounded-geo px-3 py-2 text-sm transition',
                    active
                      ? 'bg-critical/15 font-semibold text-critical'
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

function AdminGateView({
  eyebrow = 'GEO Admin',
  title,
  children,
}: {
  eyebrow?: string;
  title: string;
  children: ReactNode;
}) {
  useDocumentTitle(title);

  return (
    <div className="flex min-h-full flex-col">
      <SkipLink />
      <header className="flex shrink-0 items-center justify-between gap-2 px-4 pt-3 sm:px-6">
        <span className="geo-mono text-[11px] uppercase tracking-[0.2em] text-critical">
          GEO Admin
        </span>
        <ThemeDropdown compact />
      </header>
      <main
        id="main-content"
        tabIndex={-1}
        className="flex flex-1 items-center justify-center p-4 sm:p-6 focus:outline-none"
      >
        <div className="flex w-full max-w-md flex-col gap-4 rounded-geo border border-border bg-surface p-6 shadow-panel">
          <div>
            <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-critical">
              {eyebrow}
            </p>
            <h1 className="mt-2 text-2xl font-semibold text-text">{title}</h1>
          </div>
          {children}
        </div>
      </main>
    </div>
  );
}

export function AdminShell() {
  const stepUpOk = useAdminStore((s) => s.stepUpOk);
  const cachedStepUpExpiresAt = useAdminStore((s) => s.stepUpExpiresAt);
  const setStepUpOk = useAdminStore((s) => s.setStepUpOk);
  const clearStepUp = useAdminStore((s) => s.clearStepUp);
  const queryClient = useQueryClient();
  const location = useLocation();
  const navigate = useNavigate();
  const { theme, setTheme } = useTheme();

  const isStepUpRoute = normalizePath(location.pathname) === normalizePath(ADMIN_ROUTES.stepUp);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [clearError, setClearError] = useState<string | null>(null);
  const [nowMs, setNowMs] = useState(() => Date.now());

  useEffect(() => {
    setDrawerOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;
    const mq = window.matchMedia('(min-width: 1024px)');
    const handleBreakpoint = (e: MediaQueryListEvent | MediaQueryList) => {
      if (e.matches) {
        setDrawerOpen(false);
      }
    };
    handleBreakpoint(mq);
    mq.addEventListener('change', handleBreakpoint);
    return () => mq.removeEventListener('change', handleBreakpoint);
  }, []);

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });

  const authOwner = meQ.isSuccess && isAuthMe(meQ.data) ? meQ.data : null;
  const authenticated = authOwner !== null;
  const setupCompleted = meQ.isSuccess ? isSetupCompleted(meQ.data) : true;
  const ownerDisplayName = authOwner ? authOwner.display_name : null;
  const serverStepUpActive = authenticated && readServerStepUp(meQ.data);
  const serverStepUpExpiresAt = authOwner ? (authOwner.step_up_expires_at ?? null) : null;
  const activeStepUpExpiresAt = serverStepUpExpiresAt ?? cachedStepUpExpiresAt;

  useEffect(() => {
    if (!activeStepUpExpiresAt) return;
    const currentNow = Date.now();
    setNowMs(currentNow);
    const intervalId = window.setInterval(() => setNowMs(Date.now()), 30_000);

    const expMs = Date.parse(activeStepUpExpiresAt);
    let timeoutId: number | undefined;
    if (Number.isFinite(expMs)) {
      const delayMs = expMs - currentNow;
      if (delayMs > 0) {
        timeoutId = window.setTimeout(() => {
          setNowMs(Date.now());
          void queryClient.invalidateQueries({ queryKey: ['auth', 'me'] });
        }, Math.min(delayMs + 500, 2_147_483_000));
      }
    }
    return () => {
      window.clearInterval(intervalId);
      if (timeoutId !== undefined) window.clearTimeout(timeoutId);
    };
  }, [activeStepUpExpiresAt, queryClient]);

  useEffect(() => {
    if (meQ.isSuccess) {
      if (!authenticated) {
        clearStepUp();
      } else {
        setStepUpOk(serverStepUpActive, serverStepUpExpiresAt);
      }
    } else if (meQ.isError && isAuthBarrierError(meQ.error)) {
      clearStepUp();
    }
  }, [
    meQ.isSuccess,
    meQ.isError,
    meQ.error,
    authenticated,
    serverStepUpActive,
    serverStepUpExpiresAt,
    setStepUpOk,
    clearStepUp,
  ]);

  const endStepUpMut = useMutation({
    mutationFn: async () => {
      try {
        await api.auth.clearStepUp();
      } catch (err) {
        if (isApiClientError(err) && err.status === 401) {
          return;
        }
        if (
          isApiClientError(err) &&
          (err.status === 404 || err.status === 405 || err.status === 501)
        ) {
          try {
            await api.auth.logout();
            return;
          } catch (logoutErr) {
            if (isApiClientError(logoutErr) && logoutErr.status === 401) {
              return;
            }
            throw logoutErr;
          }
        }
        throw err;
      }
    },
    onSuccess: () => {
      setClearError(null);
      setDrawerOpen(false);
      queryClient.setQueryData<AuthMeResult | undefined>(['auth', 'me'], (prev) => {
        if (prev && isAuthMe(prev)) {
          return { ...prev, step_up_active: false, step_up_expires_at: undefined };
        }
        return prev;
      });
      queryClient.removeQueries({ queryKey: ['admin'] });
      clearStepUp();
      void queryClient.invalidateQueries({ queryKey: ['auth', 'me'] });
      navigate(ADMIN_ROUTES.stepUp, { replace: true });
    },
    onError: (err) => {
      if (isServiceUnavailable(err)) {
        setClearError('Service unavailable. Try again shortly.');
      } else if (isOfflineError(err)) {
        setClearError('You appear to be offline. Reconnect to the network and try again.');
      } else {
        setClearError('Could not end step-up session. Please try again.');
      }
    },
  });

  const signOutMut = useMutation({
    mutationFn: async () => {
      try {
        await api.auth.logout();
      } catch (err) {
        if (isApiClientError(err) && err.status === 401) {
          return;
        }
        throw err;
      }
    },
    onSuccess: () => {
      setClearError(null);
      setDrawerOpen(false);
      queryClient.setQueryData<AuthMeResult | undefined>(['auth', 'me'], {
        setup_required: false,
        setup_disabled: true,
        setup_completed: true,
        authenticated: false,
      });
      queryClient.removeQueries({ queryKey: ['admin'] });
      clearStepUp();
      void queryClient.invalidateQueries({ queryKey: ['auth', 'me'] });
      window.location.assign(resolvePublicLoginURL());
    },
    onError: (err) => {
      if (isServiceUnavailable(err)) {
        setClearError('Service unavailable. Try again shortly.');
      } else if (isOfflineError(err)) {
        setClearError('You appear to be offline. Reconnect to the network and try again.');
      } else {
        setClearError('Could not sign out. Please try again.');
      }
    },
  });

  // Server /auth/me step_up_active is the source of truth; Zustand is a cache only.
  const effectiveStepUpOk = meQ.isSuccess
    ? authenticated && serverStepUpActive
    : meQ.isError && isAuthBarrierError(meQ.error)
      ? false
      : stepUpOk;

  // Wait for initial server check on reload before deciding whether to gate.
  if ((meQ.isPending || meQ.isLoading) && !meQ.data && !stepUpOk) {
    return (
      <AdminGateView title="Checking admin session">
        <p className="text-sm text-text-muted">Verifying your admin session status…</p>
        <LoadingSkeleton rows={3} label="Checking admin session" />
      </AdminGateView>
    );
  }

  // Distinct HTTP 503 handling (UXP-11): keep URL, do not show passkey or offline copy.
  if (meQ.isError && !meQ.data && isServiceUnavailable(meQ.error)) {
    return (
      <AdminGateView title="Service unavailable">
        <div
          role="alert"
          aria-live="assertive"
          className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm"
        >
          <p className="font-medium text-warning">Service unavailable. Try again shortly.</p>
        </div>
        <div>
          <Button variant="secondary" className="min-h-11" onClick={() => void meQ.refetch()}>
            Retry
          </Button>
        </div>
      </AdminGateView>
    );
  }

  // Distinct offline handling (status === 0 / network error).
  if (meQ.isError && !meQ.data && isOfflineError(meQ.error)) {
    return (
      <AdminGateView title="Offline">
        <div
          role="alert"
          aria-live="assertive"
          className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm"
        >
          <p className="font-medium text-warning">You appear to be offline.</p>
          <p className="mt-1 text-text">
            Admin controls require a live connection. Reconnect to the network and try again.
          </p>
        </div>
        <div>
          <Button variant="secondary" className="min-h-11" onClick={() => void meQ.refetch()}>
            Retry
          </Button>
        </div>
      </AdminGateView>
    );
  }

  // Unexpected non-auth error from initial /auth/me check when outside the step-up page.
  if (meQ.isError && !meQ.data && !isAuthBarrierError(meQ.error) && !isStepUpRoute) {
    return (
      <AdminGateView title="Session check failed">
        <div
          role="alert"
          aria-live="assertive"
          className="rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm"
        >
          <p className="font-medium text-critical">Could not verify your admin session.</p>
          <p className="mt-1 text-text">Try again shortly or sign in again with your passkey.</p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="secondary" className="min-h-11" onClick={() => void meQ.refetch()}>
            Retry
          </Button>
          <a
            className="inline-flex min-h-11 items-center text-sm text-accent underline-offset-2 hover:underline"
            href={resolvePublicLoginURL()}
          >
            Open passkey sign-in
          </a>
        </div>
      </AdminGateView>
    );
  }

  // Unauthenticated or uninitialized visitor: send to sign-in or first-time setup instead of step-up.
  if (meQ.isSuccess && !authenticated) {
    const returnTarget = isStepUpRoute
      ? ADMIN_ROUTES.home
      : `${location.pathname}${location.search}`;
    if (!setupCompleted) {
      return (
        <AdminGateView eyebrow="Bootstrap required" title="Owner setup required">
          <div
            role="status"
            aria-live="polite"
            className="rounded-geo border border-border bg-surface-elevated/60 px-4 py-3 text-sm text-text"
          >
            Complete first-time owner bootstrap with your passkey before entering GEO Sentinel
            administration.
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <a
              href={resolvePublicSetupURL(returnTarget)}
              className="inline-flex min-h-11 items-center justify-center rounded-geo bg-accent px-4 py-2 text-sm font-medium text-on-accent transition hover:opacity-90"
            >
              First-time setup
            </a>
            <Button variant="secondary" className="min-h-11" onClick={() => void meQ.refetch()}>
              Retry
            </Button>
          </div>
        </AdminGateView>
      );
    }

    return (
      <AdminGateView eyebrow="Authentication required" title="Sign in required">
        <div
          role="alert"
          aria-live="assertive"
          className="rounded-geo border border-border bg-surface-elevated/60 px-4 py-3 text-sm text-text"
        >
          Sign in with your owner passkey first, then complete admin verification to open
          control-plane views.
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <a
            href={resolvePublicLoginURL(returnTarget)}
            className="inline-flex min-h-11 items-center justify-center rounded-geo bg-accent px-4 py-2 text-sm font-medium text-on-accent transition hover:opacity-90"
          >
            Sign in with passkey
          </a>
          <a
            href={resolvePublicRecoveryURL(returnTarget)}
            className="inline-flex min-h-11 items-center justify-center rounded-geo border border-border px-3 py-2 text-sm font-medium text-text transition hover:bg-surface-elevated"
          >
            Account recovery
          </a>
          <Button variant="secondary" className="min-h-11" onClick={() => void meQ.refetch()}>
            Retry
          </Button>
        </div>
      </AdminGateView>
    );
  }

  if (!effectiveStepUpOk) {
    if (!isStepUpRoute) {
      return (
        <Navigate
          to={ADMIN_ROUTES.stepUp}
          replace
          state={{ from: `${location.pathname}${location.search}` }}
        />
      );
    }
    return <Outlet />;
  }

  if (isStepUpRoute) {
    const rawFrom = (location.state as { from?: string } | null)?.from;
    const target =
      rawFrom && !rawFrom.startsWith(ADMIN_ROUTES.stepUp) ? rawFrom : ADMIN_ROUTES.home;
    return <Navigate to={target} replace />;
  }

  const activeNavItem = ADMIN_LIVE_NAV.find((item) => isNavItemActive(location.pathname, item.path));
  const activeSectionLabel = activeNavItem?.label ?? 'Control plane';
  const stepUpStatus = formatStepUpStatus(activeStepUpExpiresAt, nowMs);
  const ownerAppUrl = resolveUserAppURL();

  const handleEndStepUp = () => {
    setClearError(null);
    endStepUpMut.mutate();
  };

  return (
    <div className="flex h-full flex-col overflow-hidden lg:flex-row">
      <SkipLink />

      <aside className="hidden w-64 shrink-0 border-r border-border bg-surface/95 p-4 lg:flex lg:flex-col">
        <div className="shrink-0">
          <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-critical">GEO Admin</p>
          <p className="mt-1 text-lg font-semibold text-text">Control plane</p>
          {ownerDisplayName ? (
            <p className="mt-0.5 truncate text-xs text-text-muted">{ownerDisplayName}</p>
          ) : null}
          <StepUpStatusPill status={stepUpStatus} className="mt-3" />
          {stepUpStatus.tone === 'warning' ? (
            <Link
              to={ADMIN_ROUTES.stepUp}
              state={{ from: `${location.pathname}${location.search}` }}
              className="mt-1.5 inline-flex min-h-11 items-center text-xs font-medium text-warning underline-offset-2 hover:underline"
            >
              Refresh verification
            </Link>
          ) : null}
        </div>

        <GroupedAdminNav
          pathname={location.pathname}
          ariaLabel="Admin"
          className="mt-5 min-h-0 flex-1 overflow-y-auto pr-1"
        />

        <div className="mt-4 shrink-0 space-y-1.5 border-t border-border pt-3">
          <ThemeDropdown />
          <a
            href={ownerAppUrl}
            className="flex min-h-11 w-full items-center justify-between rounded-geo px-3 py-2 text-sm font-medium text-text-muted transition hover:bg-surface-elevated hover:text-text"
          >
            <span>Owner app</span>
            <span aria-hidden="true" className="text-xs">
              ↗
            </span>
          </a>
          <Button
            variant="ghost"
            size="md"
            className="min-h-11 w-full justify-start px-3"
            disabled={endStepUpMut.isPending || signOutMut.isPending}
            onClick={handleEndStepUp}
          >
            {endStepUpMut.isPending ? 'Ending step-up…' : 'End step-up session'}
          </Button>
          <Button
            variant="ghost"
            size="md"
            className="min-h-11 w-full justify-start px-3 text-text-muted hover:text-critical"
            disabled={signOutMut.isPending || endStepUpMut.isPending}
            onClick={() => {
              setClearError(null);
              signOutMut.mutate();
            }}
          >
            {signOutMut.isPending ? 'Signing out…' : 'Sign out'}
          </Button>
        </div>
      </aside>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="flex shrink-0 items-center justify-between gap-2 border-b border-border bg-surface/95 px-3 py-2 backdrop-blur lg:hidden">
          <div className="flex min-w-0 items-center gap-2">
            <Button
              variant="ghost"
              size="icon"
              className="min-h-11 min-w-11 shrink-0 border border-border bg-surface-elevated/60 text-text"
              aria-label="Open admin navigation"
              aria-expanded={drawerOpen}
              onClick={() => setDrawerOpen(true)}
            >
              <svg
                className="h-5 w-5"
                viewBox="0 0 20 20"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.75"
                strokeLinecap="round"
                aria-hidden="true"
              >
                <path d="M3 5h14M3 10h14M3 15h14" />
              </svg>
            </Button>
            <div className="min-w-0">
              <p className="geo-mono truncate text-[10px] uppercase leading-tight tracking-[0.2em] text-critical">
                GEO Admin
              </p>
              <p className="truncate text-sm font-semibold leading-tight text-text">
                {activeSectionLabel}
              </p>
            </div>
          </div>
          <ThemeDropdown compact />
        </header>

        <Sheet open={drawerOpen} onOpenChange={setDrawerOpen}>
          <SheetContent side="left" hideClose className="w-[min(100vw,20rem)]">
            <div className="flex items-start justify-between gap-2 border-b border-border pb-3">
              <div className="min-w-0">
                <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-critical">
                  GEO Admin
                </p>
                <SheetTitle className="mt-1 text-lg font-semibold text-text">
                  Control plane
                </SheetTitle>
                {ownerDisplayName ? (
                  <p className="mt-0.5 truncate text-xs text-text-muted">{ownerDisplayName}</p>
                ) : null}
                <SheetDescription className="sr-only">
                  Admin control-plane navigation and session controls
                </SheetDescription>
              </div>
              <SheetClose asChild>
                <Button
                  variant="secondary"
                  size="md"
                  aria-label="Close navigation"
                  className="min-h-11 min-w-11 shrink-0 px-3"
                >
                  Close
                </Button>
              </SheetClose>
            </div>

            <div className="mt-3 space-y-1">
              <StepUpStatusPill status={stepUpStatus} />
              {stepUpStatus.tone === 'warning' ? (
                <Link
                  to={ADMIN_ROUTES.stepUp}
                  state={{ from: `${location.pathname}${location.search}` }}
                  onClick={() => setDrawerOpen(false)}
                  className="inline-flex min-h-11 items-center text-xs font-medium text-warning underline-offset-2 hover:underline"
                >
                  Refresh verification
                </Link>
              ) : null}
            </div>

            <GroupedAdminNav
              pathname={location.pathname}
              ariaLabel="Admin mobile"
              onNavigate={() => setDrawerOpen(false)}
              className="mt-4"
            />

            <div className="mt-5 space-y-3 border-t border-border pt-4">
              <a
                href={ownerAppUrl}
                className="flex min-h-11 w-full items-center justify-between rounded-geo px-3 py-2 text-sm font-medium text-text-muted transition hover:bg-surface-elevated hover:text-text"
              >
                <span>Owner app</span>
                <span aria-hidden="true" className="text-xs">
                  ↗
                </span>
              </a>

              <div>
                <p className="geo-mono px-1 pb-1.5 text-[10px] uppercase tracking-[0.18em] text-text-muted">
                  Theme
                </p>
                <div className="grid grid-cols-3 gap-1.5" role="group" aria-label="Theme">
                  {THEME_MODES.map((mode) => {
                    const selected = theme === mode;
                    return (
                      <button
                        key={mode}
                        type="button"
                        aria-pressed={selected}
                        onClick={() => setTheme(mode)}
                        className={cn(
                          'inline-flex min-h-11 items-center justify-center rounded-geo border px-2 text-xs capitalize transition',
                          selected
                            ? 'border-accent/40 bg-accent/15 font-semibold text-accent'
                            : 'border-border bg-surface-elevated/60 font-medium text-text-muted hover:text-text',
                        )}
                      >
                        {mode}
                      </button>
                    );
                  })}
                </div>
              </div>

              {clearError ? (
                <div
                  role="alert"
                  aria-live="assertive"
                  className="rounded-geo border border-warning/40 bg-warning/10 px-3 py-2.5 text-xs text-warning"
                >
                  {clearError}
                </div>
              ) : null}

              <Button
                variant="ghost"
                size="md"
                className="min-h-11 w-full justify-start px-3"
                disabled={endStepUpMut.isPending || signOutMut.isPending}
                onClick={handleEndStepUp}
              >
                {endStepUpMut.isPending ? 'Ending step-up…' : 'End step-up session'}
              </Button>
              <Button
                variant="ghost"
                size="md"
                className="min-h-11 w-full justify-start px-3 text-text-muted hover:text-critical"
                disabled={signOutMut.isPending || endStepUpMut.isPending}
                onClick={() => {
                  setClearError(null);
                  signOutMut.mutate();
                }}
              >
                {signOutMut.isPending ? 'Signing out…' : 'Sign out'}
              </Button>
            </div>
          </SheetContent>
        </Sheet>

        <main
          id="main-content"
          tabIndex={-1}
          className="min-h-0 flex-1 overflow-auto focus:outline-none"
        >
          {clearError && !drawerOpen ? (
            <div className="mx-auto w-full max-w-5xl px-4 pt-4 sm:px-6">
              <div
                role="alert"
                aria-live="assertive"
                className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
              >
                {clearError}
              </div>
            </div>
          ) : null}
          <Outlet />
        </main>
      </div>
    </div>
  );
}
