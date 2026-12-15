import { Link } from 'react-router-dom';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function AuthCallbackPage() {
  const isOffline = typeof navigator !== 'undefined' && navigator.onLine === false;

  return (
    <DemoPage
      title="Auth callback"
      description="Completing passkey sign-in."
    >
      <section className="w-full space-y-4 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6">
        {isOffline ? (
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

        <p className="text-sm text-text-muted">
          If sign-in does not finish automatically, return to passkey sign-in and try again.
        </p>

        <div className="flex flex-wrap gap-3">
          <Button asChild className="min-h-11">
            <Link to={PUBLIC_ROUTES.login}>Return to passkey sign-in</Link>
          </Button>
          <Button asChild variant="secondary" className="min-h-11">
            <Link to={PUBLIC_ROUTES.recovery}>Account recovery</Link>
          </Button>
        </div>
      </section>
    </DemoPage>
  );
}
