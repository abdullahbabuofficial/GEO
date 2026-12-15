import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import {
  api,
  isApiClientError,
  isOfflineError,
  isRateLimited,
  isServiceUnavailable,
  prepareRequestOptions,
  serializeAssertion,
} from '@geo/api-client';
import { PUBLIC_ROUTES, resolveUserAppURL } from '@geo/config';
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
  const [error, setError] = useState<ErrorState | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  const loginMut = useMutation({
    mutationFn: async () => {
      if (
        typeof window === 'undefined' ||
        !window.PublicKeyCredential ||
        !navigator.credentials?.get
      ) {
        throw new Error(
          'Passkey sign-in requires a passkey-capable browser in a secure context. Try another browser or use account recovery.',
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
      window.location.assign(resolveUserAppURL());
    },
    onError: (err) => {
      setStatus(null);
      setError(describeLoginError(err));
    },
  });

  return (
    <DemoPage
      title="Passkey sign-in"
      description="Sign in with your hardware-backed passkey."
      derivedState="active"
      hideSwitcher
    >
      <section className="w-full space-y-4 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6">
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
            disabled={loginMut.isPending}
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
              to={PUBLIC_ROUTES.recovery}
            >
              Account recovery
            </Link>
          </span>
          <Link
            className="inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
            to={PUBLIC_ROUTES.setup}
          >
            First-time setup
          </Link>
        </div>
      </section>
    </DemoPage>
  );
}
