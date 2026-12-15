import { Link } from 'react-router-dom';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function HomePage() {
  return (
    <DemoPage
      title="Private location intelligence"
      description="Owner-only command center. Bootstrap once, then sign in with your passkey."
    >
      <section
        aria-labelledby="home-access-heading"
        className="w-full rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6"
      >
        <div className="grid gap-6 md:grid-cols-12 md:items-start">
          <div className="flex flex-col gap-4 md:col-span-7">
            <div>
              <h2 id="home-access-heading" className="text-lg font-semibold text-text">
                Owner access
              </h2>
              <p className="mt-1 text-sm text-text-muted">
                Authenticate with your enrolled passkey, or complete one-time owner setup on a new
                deployment.
              </p>
            </div>

            <div className="flex flex-wrap gap-3">
              <Button asChild className="min-h-11 flex-1 sm:flex-none">
                <Link to={PUBLIC_ROUTES.login}>Sign in</Link>
              </Button>
              <Button asChild variant="secondary" className="min-h-11 flex-1 sm:flex-none">
                <Link to={PUBLIC_ROUTES.setup}>First-time setup</Link>
              </Button>
            </div>

            <div className="flex flex-wrap items-center gap-x-5 gap-y-1 border-t border-border pt-3 text-sm text-text-muted">
              <Link
                className="inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
                to={PUBLIC_ROUTES.recovery}
              >
                Account recovery
              </Link>
              <Link
                className="inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
                to={PUBLIC_ROUTES.offline}
              >
                Offline guidance
              </Link>
            </div>
          </div>

          <dl className="grid gap-3 border-t border-border pt-4 text-sm md:col-span-5 md:border-t-0 md:border-l md:pt-0 md:pl-6">
            <div>
              <dt className="font-medium text-text">Single owner</dt>
              <dd className="mt-0.5 text-xs text-text-muted">
                No public registration. Setup closes permanently after bootstrap.
              </dd>
            </div>
            <div>
              <dt className="font-medium text-text">Volatile live presence</dt>
              <dd className="mt-0.5 text-xs text-text-muted">
                Live coordinates expire automatically. Trip history is stored only when you start
                recording.
              </dd>
            </div>
            <div>
              <dt className="font-medium text-text">Advisory confidence</dt>
              <dd className="mt-0.5 text-xs text-text-muted">
                Tracking is never guaranteed or completely tamper-proof.
              </dd>
            </div>
          </dl>
        </div>
      </section>
    </DemoPage>
  );
}
