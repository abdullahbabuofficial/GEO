import { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  api,
  isApiClientError,
  isAuthMe,
  isOfflineError,
  isRateLimited,
  isServiceUnavailable,
  prepareRequestOptions,
  serializeAssertion,
  type AuthMeResult,
} from '@geo/api-client';
import { ADMIN_ROUTES, resolvePublicLoginURL } from '@geo/config';
import { Button, SkipLink, StateView, useDocumentTitle } from '@geo/ui';
import { useAdminStore } from '../store/adminStore';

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
  const rawFrom = (location.state as { from?: string } | null)?.from;
  const from = rawFrom && !rawFrom.startsWith(ADMIN_ROUTES.stepUp) ? rawFrom : ADMIN_ROUTES.home;
  const [error, setError] = useState<ErrorState | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  const stepUpMut = useMutation({
    mutationFn: async () => {
      if (
        typeof window === 'undefined' ||
        !window.PublicKeyCredential ||
        !navigator.credentials?.get
      ) {
        throw new Error(
          'Admin verification requires a passkey-capable browser in a secure context.',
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
      queryClient.setQueryData<AuthMeResult | undefined>(['auth', 'me'], (prev) => {
        if (prev && isAuthMe(prev)) {
          return { ...prev, step_up_active: true };
        }
        return prev;
      });
      setStepUpOk(true);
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
    <div className="min-h-full">
      <SkipLink />
      <main
        id="main-content"
        tabIndex={-1}
        className="relative mx-auto flex min-h-full max-w-md flex-col justify-center gap-4 p-6 focus:outline-none"
      >
        <div>
          <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-critical">
            Step-up required
          </p>
          <h1 className="mt-2 text-2xl font-semibold text-text">Admin verification</h1>
          <p className="mt-2 text-sm text-text-muted">
            Admin actions need a fresh hardware passkey verification. Session sign-in alone is not
            enough.
          </p>
        </div>

        <StateView state="active" loadingProps={{ rows: 3, label: 'Preparing admin verification' }}>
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
                  href={resolvePublicLoginURL()}
                >
                  Open passkey sign-in
                </a>
              ) : null}
            </div>
          ) : null}

          <Button
            className="min-h-11"
            disabled={stepUpMut.isPending}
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
      </main>
    </div>
  );
}
