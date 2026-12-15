import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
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
} from '@geo/api-client';
import {
  PUBLIC_ROUTES,
  resolveAdminURL,
  resolvePostAuthDestination,
  safeReturnPath,
} from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

type ErrorState = {
  kind: 'service_unavailable' | 'offline' | 'rate_limited' | 'error';
  message: string;
};

function isNavigatorOffline(): boolean {
  return typeof navigator !== 'undefined' && navigator.onLine === false;
}

function describeLoginError(err: unknown): ErrorState {
  if (isServiceUnavailable(err)) {
    return {
      kind: 'service_unavailable',
      message: 'Service unavailable. Try again shortly.',
    };
  }
  if (isOfflineError(err) || isNavigatorOffline()) {
    return {
      kind: 'offline',
      message: 'Passkey sign-in requires a network connection. Reconnect and try again.',
    };
  }
  if (isRateLimited(err)) {
    return {
      kind: 'rate_limited',
      message: 'Too many sign-in attempts. Please wait a moment and try again.',
    };
  }
  if (isApiClientError(err)) {
    return {
      kind: 'error',
      message:
        err.message ||
        'Passkey sign-in was not completed. Try again or use account recovery.',
    };
  }
  if (err instanceof DOMException) {
    if (err.name === 'NotAllowedError' || err.name === 'AbortError') {
      return {
        kind: 'error',
        message: 'Passkey sign-in was not completed. Try again or use account recovery.',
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
      message:
        err.message ||
        'Your authenticator could not complete passkey sign-in. Try again or use account recovery.',
    };
  }
  return {
    kind: 'error',
    message:
      err instanceof Error
        ? err.message
        : 'Passkey sign-in was not completed. Try again or use account recovery.',
  };
}

export function LoginPage() {
  const [params] = useSearchParams();
  const [error, setError] = useState<ErrorState | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const nextSafe = safeReturnPath(params.get('next'));
  const expiredReason = params.get('reason') === 'expired';
  const destination = resolvePostAuthDestination(nextSafe);
  const isAdminNext = Boolean(nextSafe && (nextSafe === '/admin' || nextSafe.startsWith('/admin/')));
  const insecureContext = typeof window !== 'undefined' && !window.isSecureContext;

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });

  const signedInOwner = meQ.isSuccess && isAuthMe(meQ.data) ? meQ.data : null;
  const setupNeeded = meQ.isSuccess && !signedInOwner && !isSetupCompleted(meQ.data);

  const loginMut = useMutation({
    mutationFn: async () => {
      if (
        typeof window === 'undefined' ||
        !window.isSecureContext ||
        !window.PublicKeyCredential ||
        !navigator.credentials?.get
      ) {
        throw new Error(
          'Passkey sign-in requires a passkey-capable browser in a secure HTTPS context. Try another browser or use account recovery.',
        );
      }

      setStatus('Preparing passkey sign-in…');
      const begin = await api.auth.loginBegin({ step_up: false });

      setStatus('Waiting for passkey…');
      const publicKey = prepareRequestOptions(begin.options);
      const cred = (await navigator.credentials.get({
        publicKey,
      })) as PublicKeyCredential | null;

      if (!cred) {
        throw new Error('Passkey sign-in was not completed. Try again or use account recovery.');
      }

      const assertion = serializeAssertion(cred);
      setStatus('Verifying passkey…');
      return api.auth.loginFinish({
        ceremonyId: begin.ceremonyId,
        assertion,
      });
    },
    onSuccess: () => {
      setStatus('Signed in');
      setError(null);
      window.location.assign(destination);
    },
    onError: (err) => {
      setStatus(null);
      setError(describeLoginError(err));
    },
  });

  const nextQuery = nextSafe ? `?next=${encodeURIComponent(nextSafe)}` : '';

  return (
    <DemoPage
      title="Passkey sign-in"
      description="Sign in with your hardware-backed passkey."
      derivedState="active"
      hideSwitcher
    >
      <section className="w-full space-y-4 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6">
        {insecureContext ? (
          <div
            role="alert"
            aria-live="assertive"
            className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
          >
            <p className="font-medium">Secure HTTPS context required</p>
            <p className="mt-1 text-text">
              WebAuthn passkeys require HTTPS (or localhost). Open GEO Sentinel over Tailscale
              HTTPS or https://localhost:8443.
            </p>
          </div>
        ) : null}

        {expiredReason ? (
          <div
            role="alert"
            aria-live="assertive"
            className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
          >
            <p className="font-medium">Session expired</p>
            <p className="mt-1 text-text">
              Your previous session expired or was revoked. Sign in again with your passkey to
              continue.
            </p>
          </div>
        ) : null}

        {signedInOwner ? (
          <div
            role="status"
            aria-live="polite"
            className="flex flex-wrap items-center justify-between gap-3 rounded-geo border border-success/40 bg-success/10 px-4 py-3 text-sm"
          >
            <p className="text-text">
              Already signed in as{' '}
              <span className="font-semibold">{signedInOwner.display_name}</span>.
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <Button asChild variant="secondary" className="min-h-11">
                <a href={destination}>
                  {isAdminNext ? 'Continue to Admin console' : 'Open command center'}
                </a>
              </Button>
              {!isAdminNext ? (
                <a
                  className="inline-flex min-h-11 items-center px-2 text-sm text-accent underline-offset-2 hover:underline"
                  href={resolveAdminURL()}
                >
                  Admin console
                </a>
              ) : null}
            </div>
          </div>
        ) : null}

        {setupNeeded ? (
          <div
            role="status"
            aria-live="polite"
            className="flex flex-wrap items-center justify-between gap-3 rounded-geo border border-border bg-bg/60 px-4 py-3 text-sm"
          >
            <p className="text-text">
              Owner setup has not been completed on this instance yet.
            </p>
            <Link
              className="inline-flex min-h-11 items-center font-medium text-accent underline-offset-2 hover:underline"
              to={`${PUBLIC_ROUTES.setup}${nextQuery}`}
            >
              Complete first-time setup
            </Link>
          </div>
        ) : null}

        {error ? (
          <div
            role="alert"
            aria-live="assertive"
            className={
              error.kind === 'service_unavailable' ||
              error.kind === 'offline' ||
              error.kind === 'rate_limited'
                ? 'rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning'
                : 'rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm text-critical'
            }
          >
            <p className="font-medium">
              {error.kind === 'service_unavailable'
                ? 'Service unavailable'
                : error.kind === 'offline'
                  ? 'Network unavailable'
                  : error.kind === 'rate_limited'
                    ? 'Too many attempts'
                    : 'Passkey sign-in was not completed'}
            </p>
            <p className="mt-1 text-text">{error.message}</p>
            {error.kind === 'offline' ? (
              <p className="mt-2">
                <Link
                  className="inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
                  to={PUBLIC_ROUTES.offline}
                >
                  Offline guidance
                </Link>
              </p>
            ) : null}
          </div>
        ) : null}

        <div className="flex flex-wrap items-center gap-3">
          <Button
            className="min-h-11 w-full sm:w-auto"
            disabled={loginMut.isPending || insecureContext}
            onClick={() => {
              setError(null);
              loginMut.mutate();
            }}
          >
            {loginMut.isPending ? 'Waiting for passkey…' : 'Continue with passkey'}
          </Button>
        </div>

        {status ? (
          <p role="status" aria-live="polite" className="text-sm text-text-muted">
            {status}
          </p>
        ) : null}

        <p className="text-sm text-text-muted">
          Sign in with your passkey using your device authenticator or security key.
        </p>

        <div className="flex flex-wrap items-center gap-x-5 gap-y-1 border-t border-border pt-3 text-sm text-text-muted">
          <span>
            Lost access?{' '}
            <Link
              className="inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
              to={`${PUBLIC_ROUTES.recovery}${nextQuery}`}
            >
              Account recovery
            </Link>
          </span>
          <Link
            className="inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
            to={`${PUBLIC_ROUTES.setup}${nextQuery}`}
          >
            First-time setup
          </Link>
        </div>
      </section>
    </DemoPage>
  );
}
