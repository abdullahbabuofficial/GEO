import { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  isApiClientError,
  isAuthMe,
  isOfflineError,
  isRateLimited,
  isServiceUnavailable,
  isSetupCompleted,
  prepareRequestOptions,
  serializeAssertion,
  type AuthMeResult,
} from '@geo/api-client';
import {
  ADMIN_ROUTES,
  resolvePublicLoginURL,
  resolvePublicRecoveryURL,
  resolvePublicSetupURL,
  resolveUserAppURL,
} from '@geo/config';
import {
  Button,
  Dropdown,
  DropdownContent,
  DropdownItem,
  DropdownTrigger,
  SkipLink,
  StateView,
  useDocumentTitle,
  useTheme,
  type ThemeMode,
} from '@geo/ui';
import { useAdminStore } from '../store/adminStore';

const THEME_MODES: readonly ThemeMode[] = ['dark', 'light', 'system'];

type ErrorState = {
  kind: 'service_unavailable' | 'offline' | 'rate_limited' | 'error';
  message: string;
};

function describeStepUpError(err: unknown): ErrorState {
  if (isServiceUnavailable(err)) {
    return {
      kind: 'service_unavailable',
      message: 'Service unavailable. Try again shortly.',
    };
  }
  if (isOfflineError(err)) {
    return {
      kind: 'offline',
      message: 'You appear to be offline. Reconnect to the network and try again.',
    };
  }
  if (isRateLimited(err)) {
    return {
      kind: 'rate_limited',
      message: 'Too many verification attempts. Wait a moment before retrying.',
    };
  }
  if (isApiClientError(err)) {
    if (err.status === 401) {
      return {
        kind: 'error',
        message: 'Sign in with your passkey first, then return here to complete admin verification.',
      };
    }
    return {
      kind: 'error',
      message: err.message || 'Passkey verification did not complete. Try again.',
    };
  }
  if (err instanceof DOMException) {
    if (err.name === 'NotAllowedError') {
      return {
        kind: 'error',
        message: 'Hardware passkey verification was cancelled or timed out. Try again when ready.',
      };
    }
    if (err.name === 'SecurityError') {
      return {
        kind: 'error',
        message:
          'Origin or relying party check failed. Access GEO Sentinel over HTTPS (such as your Tailscale HTTPS URL or https://localhost:8443).',
      };
    }
    return {
      kind: 'error',
      message: err.message || 'Authenticator could not complete passkey verification.',
    };
  }
  return {
    kind: 'error',
    message: err instanceof Error ? err.message : 'Passkey verification did not complete.',
  };
}

export function StepUpPage() {
  useDocumentTitle('Admin verification');

  const setStepUpOk = useAdminStore((s) => s.setStepUpOk);
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const location = useLocation();
  const { theme, setTheme } = useTheme();
  const rawFrom = (location.state as { from?: string } | null)?.from;
  const from = rawFrom && !rawFrom.startsWith(ADMIN_ROUTES.stepUp) ? rawFrom : ADMIN_ROUTES.home;
  const [error, setError] = useState<ErrorState | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });

  const authOwner = meQ.isSuccess && isAuthMe(meQ.data) ? meQ.data : null;
  const authenticated = authOwner !== null;
  const setupCompleted = meQ.isSuccess ? isSetupCompleted(meQ.data) : true;
  const insecureContext = typeof window !== 'undefined' && !window.isSecureContext;

  const stepUpMut = useMutation({
    mutationFn: async () => {
      if (
        typeof window === 'undefined' ||
        !window.isSecureContext ||
        !window.PublicKeyCredential ||
        !navigator.credentials?.get
      ) {
        throw new Error(
          'Admin verification requires a passkey-capable browser in a secure HTTPS context.',
        );
      }

      setStatus('Checking owner session…');
      const me = await api.auth.me();
      if (!isAuthMe(me)) {
        throw new Error('Sign in with your passkey first before completing admin verification.');
      }

      setStatus('Requesting verification challenge…');
      const begin = await api.auth.loginBegin({ step_up: true });

      setStatus('Waiting for passkey…');
      const publicKey = prepareRequestOptions(begin.options);
      const cred = (await navigator.credentials.get({
        publicKey,
      })) as PublicKeyCredential | null;

      if (!cred) {
        throw new Error('Hardware passkey prompt was cancelled.');
      }

      const assertion = serializeAssertion(cred);
      setStatus('Verifying passkey…');
      return api.auth.loginFinish({
        ceremonyId: begin.ceremonyId,
        assertion,
        sessionId: me.session_id,
        step_up: true,
      });
    },
    onSuccess: (res) => {
      setError(null);
      if (res.stepUp === false) {
        setStatus(null);
        setError({
          kind: 'error',
          message: 'Server did not confirm elevated verification. Try again with your passkey.',
        });
        return;
      }
      const exp = res.step_up_expires_at ?? null;
      queryClient.setQueryData<AuthMeResult | undefined>(['auth', 'me'], (prev) => {
        if (prev && isAuthMe(prev)) {
          return {
            ...prev,
            step_up_active: true,
            step_up_expires_at: exp ?? undefined,
          };
        }
        return prev;
      });
      setStepUpOk(true, exp);
      void queryClient.invalidateQueries({ queryKey: ['auth', 'me'] });
      navigate(from, { replace: true });
    },
    onError: (err) => {
      setStatus(null);
      setError(describeStepUpError(err));
    },
  });

  const isWarningError =
    error?.kind === 'service_unavailable' ||
    error?.kind === 'offline' ||
    error?.kind === 'rate_limited';

  return (
    <div className="flex min-h-full flex-col">
      <SkipLink />

      <header className="flex shrink-0 items-center justify-between gap-2 px-4 pt-3 sm:px-6">
        <span className="geo-mono text-[11px] uppercase tracking-[0.2em] text-critical">
          GEO Admin
        </span>
        <Dropdown>
          <DropdownTrigger asChild>
            <Button
              variant="ghost"
              size="md"
              className="min-h-11 px-3 text-xs sm:text-sm"
              aria-label={`Theme: ${theme}`}
            >
              Theme: {theme}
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
      </header>

      <main
        id="main-content"
        tabIndex={-1}
        className="flex flex-1 items-center justify-center p-4 sm:p-6 focus:outline-none"
      >
        <div className="flex w-full max-w-md flex-col gap-5 rounded-geo border border-border bg-surface p-6 shadow-panel">
          <div>
            <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-critical">
              Step-up required
            </p>
            <h1 className="mt-2 text-2xl font-semibold text-text">Admin verification</h1>
            <p className="mt-2 text-sm text-text-muted">
              Admin actions need a fresh hardware passkey verification. Session sign-in alone is not
              enough.
            </p>
            {authOwner ? (
              <p className="mt-2 text-xs text-text-muted">
                Signed in as <span className="font-medium text-text">{authOwner.display_name}</span>
              </p>
            ) : null}
          </div>

          <StateView
            state={meQ.isPending && !meQ.data ? 'loading' : 'active'}
            loadingProps={{ rows: 3, label: 'Checking owner session' }}
          >
            {insecureContext ? (
              <div
                role="alert"
                aria-live="assertive"
                className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
              >
                <p className="font-medium">Secure HTTPS context required</p>
                <p className="mt-1 text-text">
                  WebAuthn passkeys require HTTPS (or localhost). Open GEO Sentinel via your
                  Tailscale HTTPS address or https://localhost:8443.
                </p>
              </div>
            ) : null}

            {meQ.isSuccess && !authenticated ? (
              <div
                role="alert"
                aria-live="assertive"
                className="mb-4 rounded-geo border border-border bg-surface-elevated/60 px-4 py-3 text-sm"
              >
                <p className="font-medium text-text">
                  {setupCompleted ? 'Sign in required' : 'Owner setup required'}
                </p>
                <p className="mt-1 text-text-muted">
                  {setupCompleted
                    ? 'Sign in with your passkey first, then return here to elevate for admin actions.'
                    : 'Complete first-time owner bootstrap before signing in to administration.'}
                </p>
                <div className="mt-2 flex flex-wrap gap-3">
                  <a
                    className="inline-flex min-h-11 items-center text-sm font-medium text-accent underline-offset-2 hover:underline"
                    href={
                      setupCompleted
                        ? resolvePublicLoginURL(from)
                        : resolvePublicSetupURL(from)
                    }
                  >
                    {setupCompleted ? 'Sign in with passkey' : 'First-time setup'}
                  </a>
                  {setupCompleted ? (
                    <a
                      className="inline-flex min-h-11 items-center text-sm text-text-muted underline-offset-2 hover:text-accent hover:underline"
                      href={resolvePublicRecoveryURL(from)}
                    >
                      Account recovery
                    </a>
                  ) : null}
                </div>
              </div>
            ) : null}

            {meQ.isError && !error ? (
              <div
                role="alert"
                aria-live="assertive"
                className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
              >
                <p className="font-medium">
                  {isOfflineError(meQ.error)
                    ? 'You appear to be offline'
                    : isServiceUnavailable(meQ.error)
                      ? 'Service unavailable'
                      : 'Could not verify session status'}
                </p>
                <p className="mt-1 text-text">
                  {isOfflineError(meQ.error)
                    ? 'Reconnect to the network and retry.'
                    : 'Try again shortly.'}
                </p>
              </div>
            ) : null}

            {error ? (
              <div
                role="alert"
                aria-live="assertive"
                className={
                  isWarningError
                    ? 'mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning'
                    : 'mb-4 rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm text-critical'
                }
              >
                <p className="font-medium">
                  {error.kind === 'service_unavailable'
                    ? 'Service unavailable'
                    : error.kind === 'offline'
                      ? 'You are offline'
                      : error.kind === 'rate_limited'
                        ? 'Verification rate limited'
                        : 'Passkey verification failed'}
                </p>
                <p className="mt-1 text-text">{error.message}</p>
                {error.kind === 'error' ? (
                  <a
                    className="mt-2 inline-flex min-h-11 items-center text-sm text-accent underline-offset-2 hover:underline"
                    href={resolvePublicLoginURL(from)}
                  >
                    Open passkey sign-in
                  </a>
                ) : null}
              </div>
            ) : null}

            <Button
              className="min-h-11 w-full"
              disabled={stepUpMut.isPending || insecureContext || (meQ.isSuccess && !authenticated)}
              onClick={() => {
                setError(null);
                stepUpMut.mutate();
              }}
            >
              {stepUpMut.isPending ? 'Waiting for passkey…' : 'Verify with passkey'}
            </Button>

            {status ? (
              <p role="status" aria-live="polite" className="mt-3 text-sm text-text-muted">
                {status}
              </p>
            ) : null}
          </StateView>

          <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 border-t border-border pt-3 text-sm">
            <a
              className="inline-flex min-h-11 items-center text-text-muted underline-offset-2 transition hover:text-accent hover:underline"
              href={resolvePublicLoginURL(from)}
            >
              Passkey sign-in
            </a>
            <a
              className="inline-flex min-h-11 items-center text-text-muted underline-offset-2 transition hover:text-accent hover:underline"
              href={resolveUserAppURL()}
            >
              Owner command center
            </a>
          </div>
        </div>
      </main>
    </div>
  );
}
