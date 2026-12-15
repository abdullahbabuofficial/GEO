import { useEffect, useState, type ReactNode } from 'react';
import { Navigate, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  isApiClientError,
  isAuthBarrierError,
  isAuthMe,
  isOfflineError,
  isServiceUnavailable,
  type AuthMeResult,
} from '@geo/api-client';
import {
  ADMIN_LIVE_NAV,
  ADMIN_ROUTES,
  ADMIN_SAMPLE_NAV,
  resolvePublicLoginURL,
} from '@geo/config';
import { Button, cn, LoadingSkeleton, SkipLink, useDocumentTitle } from '@geo/ui';
import { useAdminStore } from '../store/adminStore';

function readServerStepUp(data: AuthMeResult | undefined): boolean {
  if (!data) return false;
  if (isAuthMe(data)) return data.step_up_active === true;
  return (data as { step_up_active?: unknown }).step_up_active === true;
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
    <div className="min-h-full">
      <SkipLink />
      <main
        id="main-content"
        tabIndex={-1}
        className="relative mx-auto flex min-h-full max-w-md flex-col justify-center gap-4 p-6 focus:outline-none"
      >
        <div>
          <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-critical">{eyebrow}</p>
          <h1 className="mt-2 text-2xl font-semibold text-text">{title}</h1>
        </div>
        {children}
      </main>
    </div>
  );
}

export function AdminShell() {
  const stepUpOk = useAdminStore((s) => s.stepUpOk);
  const setStepUpOk = useAdminStore((s) => s.setStepUpOk);
  const clearStepUp = useAdminStore((s) => s.clearStepUp);
  const queryClient = useQueryClient();
  const location = useLocation();
  const navigate = useNavigate();

  const isStepUpRoute = location.pathname === ADMIN_ROUTES.stepUp;
  const isOnSampleRoute = ADMIN_SAMPLE_NAV.some((item) => location.pathname === item.path);
  const [sampleNavOpen, setSampleNavOpen] = useState(isOnSampleRoute);
  const [clearError, setClearError] = useState<string | null>(null);

  useEffect(() => {
    if (isOnSampleRoute) {
      setSampleNavOpen(true);
    }
  }, [isOnSampleRoute]);

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });

  const serverStepUpActive = meQ.isSuccess && readServerStepUp(meQ.data);
  const serverStepUpExpiresAt =
    meQ.isSuccess && isAuthMe(meQ.data) ? (meQ.data.step_up_expires_at ?? null) : null;

  useEffect(() => {
    if (meQ.isSuccess) {
      setStepUpOk(serverStepUpActive, serverStepUpExpiresAt);
    } else if (meQ.isError && isAuthBarrierError(meQ.error)) {
      clearStepUp();
    }
  }, [
    meQ.isSuccess,
    meQ.isError,
    meQ.error,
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

  // Server /auth/me step_up_active is the source of truth; Zustand is a cache only.
  const effectiveStepUpOk = meQ.isSuccess
    ? serverStepUpActive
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

  return (
    <div className="flex min-h-full">
      <SkipLink />

      <aside className="hidden w-60 shrink-0 flex-col border-r border-border bg-surface/90 p-4 lg:flex">
        <div>
          <p className="geo-mono text-[10px] uppercase tracking-[0.25em] text-critical">GEO Admin</p>
          <p className="mt-1 text-lg font-semibold text-text">Control plane</p>
        </div>

        <nav className="mt-8 flex flex-col gap-1" aria-label="Admin">
          {ADMIN_LIVE_NAV.map((item) => (
            <NavLink
              key={item.id}
              to={item.path}
              end={item.path === ADMIN_ROUTES.home}
              className={({ isActive }) =>
                cn(
                  'flex min-h-11 items-center rounded-geo px-3 py-2 text-sm font-medium transition',
                  isActive
                    ? 'bg-critical/15 text-critical'
                    : 'text-text-muted hover:bg-surface-elevated hover:text-text',
                )
              }
            >
              {item.label}
            </NavLink>
          ))}
        </nav>

        <div className="mt-6 border-t border-border pt-4">
          <button
            type="button"
            aria-expanded={sampleNavOpen}
            aria-controls="admin-sample-nav-desktop"
            onClick={() => setSampleNavOpen((open) => !open)}
            className="flex min-h-11 w-full items-center justify-between rounded-geo px-3 py-2 text-left text-xs font-medium text-warning transition hover:bg-surface-elevated"
          >
            <span className="flex items-center gap-2">
              <span className="geo-mono uppercase tracking-[0.14em]">Not live</span>
              <span className="rounded-md border border-warning/35 bg-warning/10 px-1.5 py-0.5 text-[10px] font-medium text-warning">
                Sample
              </span>
            </span>
            <span aria-hidden="true" className="geo-mono text-xs">
              {sampleNavOpen ? '−' : '+'}
            </span>
          </button>

          {sampleNavOpen ? (
            <nav
              id="admin-sample-nav-desktop"
              className="mt-1 flex flex-col gap-1 pl-1"
              aria-label="Not live previews"
            >
              {ADMIN_SAMPLE_NAV.map((item) => (
                <NavLink
                  key={item.id}
                  to={item.path}
                  className={({ isActive }) =>
                    cn(
                      'flex min-h-11 items-center justify-between rounded-geo px-3 py-2 text-xs font-medium transition',
                      isActive
                        ? 'border border-warning/40 bg-warning/15 text-warning'
                        : 'text-text-muted hover:bg-surface-elevated hover:text-text',
                    )
                  }
                >
                  <span>{item.label}</span>
                  <span className="geo-mono text-[10px] uppercase text-warning">Sample</span>
                </NavLink>
              ))}
            </nav>
          ) : null}
        </div>

        <div className="mt-auto pt-6">
          <Button
            variant="ghost"
            size="md"
            className="min-h-11 w-full justify-start"
            disabled={endStepUpMut.isPending}
            onClick={() => {
              setClearError(null);
              endStepUpMut.mutate();
            }}
          >
            {endStepUpMut.isPending ? 'Ending step-up…' : 'End step-up session'}
          </Button>
        </div>
      </aside>

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <header className="border-b border-border bg-surface/90 px-4 py-3 lg:hidden">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <p className="geo-mono text-[10px] uppercase tracking-[0.2em] text-critical">
                GEO Admin
              </p>
              <p className="text-sm font-semibold text-text">Control plane</p>
            </div>
            <Button
              variant="ghost"
              size="sm"
              className="min-h-11 px-3"
              disabled={endStepUpMut.isPending}
              onClick={() => {
                setClearError(null);
                endStepUpMut.mutate();
              }}
            >
              {endStepUpMut.isPending ? 'Ending…' : 'End step-up session'}
            </Button>
          </div>

          <nav className="mt-2 flex flex-wrap items-center gap-2" aria-label="Admin mobile">
            {ADMIN_LIVE_NAV.map((item) => (
              <NavLink
                key={item.id}
                to={item.path}
                end={item.path === ADMIN_ROUTES.home}
                className={({ isActive }) =>
                  cn(
                    'inline-flex min-h-11 items-center rounded-geo px-3 py-2 text-xs font-medium transition',
                    isActive
                      ? 'bg-critical/20 text-critical'
                      : 'bg-surface-elevated text-text-muted hover:text-text',
                  )
                }
              >
                {item.label}
              </NavLink>
            ))}
          </nav>

          <div className="mt-2">
            <button
              type="button"
              aria-expanded={sampleNavOpen}
              aria-controls="admin-sample-nav-mobile"
              onClick={() => setSampleNavOpen((open) => !open)}
              className="inline-flex min-h-11 items-center gap-2 rounded-geo border border-warning/40 bg-warning/10 px-3 py-2 text-xs font-medium text-warning transition hover:bg-warning/20"
            >
              <span>Not live</span>
              <span aria-hidden="true" className="geo-mono text-xs">
                {sampleNavOpen ? '−' : '+'}
              </span>
            </button>

            {sampleNavOpen ? (
              <nav
                id="admin-sample-nav-mobile"
                className="mt-2 flex flex-wrap items-center gap-2"
                aria-label="Not live previews mobile"
              >
                {ADMIN_SAMPLE_NAV.map((item) => (
                  <NavLink
                    key={item.id}
                    to={item.path}
                    className={({ isActive }) =>
                      cn(
                        'inline-flex min-h-11 items-center rounded-geo border px-3 py-2 text-xs font-medium transition',
                        isActive
                          ? 'border-warning/40 bg-warning/15 text-warning'
                          : 'border-border bg-surface text-text-muted hover:text-text',
                      )
                    }
                  >
                    {item.label}
                  </NavLink>
                ))}
              </nav>
            ) : null}
          </div>
        </header>

        <main
          id="main-content"
          tabIndex={-1}
          className="min-h-0 flex-1 overflow-auto focus:outline-none"
        >
          {clearError ? (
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
