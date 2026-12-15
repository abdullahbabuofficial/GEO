import { Link } from 'react-router-dom';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function OfflinePage() {
  return (
    <DemoPage
      title="Offline"
      description="Network unavailable."
    >
      <section
        aria-labelledby="offline-status-heading"
        className="w-full space-y-4 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6"
      >
        <div
          role="status"
          aria-live="polite"
          className="rounded-geo border border-warning/40 bg-warning/10 p-4 text-sm"
        >
          <h2 id="offline-status-heading" className="font-medium text-warning">
            Limited connectivity
          </h2>
          <p className="mt-2 text-text">
            Sign-in and live tracking need a network connection. No cached coordinates are displayed
            while offline.
          </p>
          <p className="mt-2 text-text-muted">
            Browser background tracking is limited by the platform — install the user app or native
            companion apps for stronger continuity, though continuous coverage is never guaranteed.
          </p>
        </div>

        <div className="flex flex-wrap gap-3">
          <Button
            type="button"
            className="min-h-11"
            onClick={() => window.location.reload()}
          >
            Retry connection
          </Button>
          <Button asChild variant="secondary" className="min-h-11">
            <Link to={PUBLIC_ROUTES.home}>Return home</Link>
          </Button>
        </div>
      </section>
    </DemoPage>
  );
}
