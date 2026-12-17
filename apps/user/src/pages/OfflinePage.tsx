import { Link } from 'react-router-dom';
import { APP_ROUTES } from '@geo/config';
import { Button, SkipLink, useDocumentTitle } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export interface OfflinePageProps {
  /** Called when the owner triggers Retry; defaults to reloading the current page. */
  onRetry?: () => void;
  /** Render outside AppShell's main landmark (e.g. offline reload when session check cannot reach the network). */
  standalone?: boolean;
}

function OfflineGuidanceBody({ onRetry }: { onRetry?: () => void }) {
  const handleRetry = () => {
    if (onRetry) {
      onRetry();
      return;
    }
    window.location.reload();
  };

  return (
    <section className="w-full space-y-4 rounded-geo border border-warning/40 bg-surface p-6">
      <div className="space-y-2">
        <p className="text-sm font-semibold text-warning">Limited offline mode</p>
        <p className="text-sm text-text-muted">
          Cached screens remain available while disconnected, but live device status, alerts, and
          carrier verification require a network connection.
        </p>
        <p className="text-sm text-text-muted">
          Browser background tracking is limited by platform policies — continuous tracking needs
          the native companion apps where available.
        </p>
      </div>
      <div className="flex flex-wrap gap-3 pt-1">
        <Button className="min-h-11" onClick={handleRetry}>
          Retry
        </Button>
        <Button asChild variant="secondary" className="min-h-11">
          <Link to={APP_ROUTES.home} onClick={() => onRetry?.()}>
            Return to Home
          </Link>
        </Button>
      </div>
    </section>
  );
}

export function OfflinePage({ onRetry, standalone = false }: OfflinePageProps) {
  useDocumentTitle("You're offline");

  if (standalone) {
    return (
      <div className="flex min-h-full flex-col">
        <SkipLink />
        <main
          id="main-content"
          tabIndex={-1}
          className="mx-auto flex w-full max-w-3xl flex-1 flex-col justify-center gap-4 p-4 sm:p-6 focus:outline-none"
        >
          <header>
            <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">
              GEO Sentinel
            </p>
            <h1 className="mt-1 text-2xl font-semibold tracking-tight text-text">
              You&apos;re offline
            </h1>
            <p className="mt-1 text-sm text-text-muted">
              You are viewing the installable shell without a network connection.
            </p>
          </header>
          <OfflineGuidanceBody onRetry={onRetry} />
        </main>
      </div>
    );
  }

  return (
    <DemoPage
      title="You're offline"
      description="You are viewing the installable shell without a network connection."
      derivedState="active"
    >
      <OfflineGuidanceBody onRetry={onRetry} />
    </DemoPage>
  );
}
