import { useEffect } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import {
  api,
  isAuthMe,
  isOfflineError,
  isServiceUnavailable,
} from '@geo/api-client';
import {
  PUBLIC_ROUTES,
  resolvePostAuthDestination,
  safeReturnPath,
} from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function AuthCallbackPage() {
  const [params] = useSearchParams();
  const isOffline = typeof navigator !== 'undefined' && navigator.onLine === false;
  const nextRaw = params.get('next');
  const nextSafe = safeReturnPath(nextRaw);
  const errorParam = params.get('error');
  const reasonParam = params.get('reason');

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
    enabled: !errorParam,
  });

  const signedInOwner = meQ.isSuccess && isAuthMe(meQ.data) ? meQ.data : null;
  const destination = resolvePostAuthDestination(nextSafe);

  useEffect(() => {
    if (signedInOwner && !errorParam) {
      window.location.assign(destination);
    }
  }, [signedInOwner, errorParam, destination]);

  const loginLink = nextSafe
    ? `${PUBLIC_ROUTES.login}?next=${encodeURIComponent(nextSafe)}`
    : PUBLIC_ROUTES.login;

  return (
    <DemoPage
      title="Auth callback"
      description="Completing passkey sign-in."
      derivedState={!errorParam && meQ.isPending ? 'loading' : 'active'}
      hideSwitcher
    >
      <section className="w-full space-y-4 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6">
        {isOffline || (meQ.isError && isOfflineError(meQ.error)) ? (
          <div
            role="alert"
            aria-live="assertive"
            className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
          >
            <p className="font-medium">Network unavailable</p>
            <p className="mt-1 text-text">
              Sign-in requires a network connection. Reconnect and return to passkey sign-in.
            </p>
          </div>
        ) : null}

        {meQ.isError && isServiceUnavailable(meQ.error) ? (
          <div
            role="alert"
            aria-live="assertive"
            className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
          >
            <p className="font-medium">Service unavailable</p>
            <p className="mt-1 text-text">The authentication service could not be reached. Try again shortly.</p>
          </div>
        ) : null}

        {errorParam ? (
          <div
            role="alert"
            aria-live="assertive"
            className="rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm text-critical"
          >
            <p className="font-medium">Sign-in interrupted</p>
            <p className="mt-1 text-text">{errorParam}</p>
          </div>
        ) : reasonParam === 'expired' ? (
          <div
            role="alert"
            aria-live="assertive"
            className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
          >
            <p className="font-medium">Session expired</p>
            <p className="mt-1 text-text">Sign in with your passkey again to continue.</p>
          </div>
        ) : null}

        {signedInOwner ? (
          <div
            role="status"
            aria-live="polite"
            className="space-y-3 rounded-geo border border-success/40 bg-success/10 px-4 py-3 text-sm"
          >
            <p className="font-medium text-text">
              Signed in as {signedInOwner.display_name}. Redirecting…
            </p>
            <Button asChild className="min-h-11">
              <a href={destination}>Continue</a>
            </Button>
          </div>
        ) : (
          <p className="text-sm text-text-muted">
            If sign-in does not finish automatically, return to passkey sign-in and try again.
          </p>
        )}

        <div className="flex flex-wrap gap-3">
          <Button asChild className="min-h-11">
            <Link to={loginLink}>Return to passkey sign-in</Link>
          </Button>
          <Button asChild variant="secondary" className="min-h-11">
            <Link to={PUBLIC_ROUTES.recovery}>Account recovery</Link>
          </Button>
        </div>
      </section>
    </DemoPage>
  );
}
