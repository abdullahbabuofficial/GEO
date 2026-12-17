import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import {
  api,
  isApiClientError,
  isAuthMe,
  isOfflineError,
  isRateLimited,
  isServiceUnavailable,
  isSetupCompleted,
} from '@geo/api-client';
import { APP_ROUTES, PUBLIC_ROUTES, resolveUserAppURL, safeReturnPath } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  code: z.string().trim().min(8, 'Recovery code required'),
});

type Values = z.infer<typeof schema>;

type ErrorState = {
  kind: 'service_unavailable' | 'offline' | 'rate_limited' | 'error';
  message: string;
};

function isNavigatorOffline(): boolean {
  return typeof navigator !== 'undefined' && navigator.onLine === false;
}

function describeRecoveryError(err: unknown): ErrorState {
  if (isServiceUnavailable(err)) {
    return {
      kind: 'service_unavailable',
      message: 'Service unavailable. Try again shortly.',
    };
  }
  if (isOfflineError(err) || isNavigatorOffline()) {
    return {
      kind: 'offline',
      message: 'Account recovery requires a network connection. Reconnect and try again.',
    };
  }
  if (isRateLimited(err)) {
    return {
      kind: 'rate_limited',
      message:
        'Too many recovery attempts. Account recovery is temporarily locked — please wait before trying again.',
    };
  }
  if (isApiClientError(err)) {
    return {
      kind: 'error',
      message: err.message || 'Recovery code could not be verified. Check the code and try again.',
    };
  }
  return {
    kind: 'error',
    message: 'Recovery code could not be verified. Check the code and try again.',
  };
}

export function RecoveryPage() {
  const [params] = useSearchParams();
  const [error, setError] = useState<ErrorState | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const nextSafe = safeReturnPath(params.get('next'));
  const nextQuery = nextSafe ? `?next=${encodeURIComponent(nextSafe)}` : '';

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });

  const signedInOwner = meQ.isSuccess && isAuthMe(meQ.data) ? meQ.data : null;
  const setupNeeded = meQ.isSuccess && !signedInOwner && !isSetupCompleted(meQ.data);

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema) });

  const recoveryMut = useMutation({
    mutationFn: async (values: Values) => {
      setStatus('Verifying recovery code…');
      return api.auth.recovery({ code: values.code.trim() });
    },
    onSuccess: () => {
      setError(null);
      setStatus('Recovery accepted — register a new passkey in Security');
      window.location.assign(resolveUserAppURL(`${APP_ROUTES.security}?rebind=1`));
    },
    onError: (err) => {
      setStatus(null);
      setError(describeRecoveryError(err));
    },
  });

  return (
    <DemoPage
      title="Recovery"
      description="Recovery requires an approved offline recovery code. A successful code restores the owner session so you can register a new passkey from Security."
      derivedState="active"
      hideSwitcher
    >
      <section className="w-full space-y-4 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6">
        {signedInOwner ? (
          <div
            role="status"
            aria-live="polite"
            className="flex flex-wrap items-center justify-between gap-3 rounded-geo border border-success/40 bg-success/10 px-4 py-3 text-sm"
          >
            <p className="text-text">
              Currently signed in as{' '}
              <span className="font-semibold">{signedInOwner.display_name}</span>. Consuming a
              recovery code will revoke existing passkeys and sessions.
            </p>
            <Button asChild variant="secondary" className="min-h-11">
              <a href={resolveUserAppURL(APP_ROUTES.security)}>Open Security settings</a>
            </Button>
          </div>
        ) : null}

        {setupNeeded ? (
          <div
            role="status"
            aria-live="polite"
            className="flex flex-wrap items-center justify-between gap-3 rounded-geo border border-border bg-bg/60 px-4 py-3 text-sm"
          >
            <p className="text-text">Owner bootstrap has not been completed yet.</p>
            <Link
              className="inline-flex min-h-11 items-center font-medium text-accent underline-offset-2 hover:underline"
              to={`${PUBLIC_ROUTES.setup}${nextQuery}`}
            >
              First-time setup
            </Link>
          </div>
        ) : null}

        <form
          className="max-w-xl space-y-4"
          onSubmit={handleSubmit((values) => {
            setError(null);
            recoveryMut.mutate(values);
          })}
          noValidate
        >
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
                      ? 'Temporarily locked out'
                      : 'Recovery failed'}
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

          <label className="block text-sm">
            <span className="text-text-muted">Recovery code</span>
            <input
              className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 font-mono text-sm text-text"
              placeholder="Enter one-time recovery code"
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              aria-invalid={Boolean(errors.code)}
              aria-describedby={errors.code ? 'recovery-code-error' : undefined}
              {...register('code')}
            />
            {errors.code ? (
              <span id="recovery-code-error" className="mt-1 block text-xs text-critical">
                {errors.code.message}
              </span>
            ) : null}
          </label>

          <div className="flex flex-wrap items-center gap-3">
            <Button
              type="submit"
              variant="secondary"
              className="min-h-11"
              disabled={recoveryMut.isPending}
            >
              {recoveryMut.isPending ? 'Verifying…' : 'Verify recovery code'}
            </Button>
          </div>

          {status ? (
            <p role="status" aria-live="polite" className="text-sm text-text-muted">
              {status}
            </p>
          ) : null}

          <p className="border-t border-border pt-3 text-sm text-text-muted">
            Back to{' '}
            <Link
              className="inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
              to={`${PUBLIC_ROUTES.login}${nextQuery}`}
            >
              passkey sign-in
            </Link>
            .
          </p>
        </form>
      </section>
    </DemoPage>
  );
}
