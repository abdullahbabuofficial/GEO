import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, isAuthMe, isSetupCompleted } from '@geo/api-client';
import { PUBLIC_ROUTES, resolveAdminURL, resolveUserAppURL } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function HomePage() {
  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });

  const signedInOwner = meQ.isSuccess && isAuthMe(meQ.data) ? meQ.data : null;
  const setupIncomplete =
    meQ.isSuccess && !signedInOwner && !isSetupCompleted(meQ.data);
  const showAdminConsole = meQ.isSuccess && !setupIncomplete;

  return (
    <DemoPage
      title="Private location intelligence"
      description="Owner-only command center. Bootstrap once, then sign in with your passkey."
    >
      {signedInOwner ? (
        <div
          role="status"
          aria-live="polite"
          className="flex flex-wrap items-center justify-between gap-3 rounded-geo border border-success/40 bg-success/10 px-4 py-3 text-sm"
        >
          <p className="text-text">
            Signed in as <span className="font-semibold">{signedInOwner.display_name}</span>.
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <Button asChild size="md" className="min-h-11">
              <a href={resolveUserAppURL()}>Open command center</a>
            </Button>
            <Button asChild variant="secondary" size="md" className="min-h-11">
              <a href={resolveAdminURL()}>Admin console</a>
            </Button>
          </div>
        </div>
      ) : null}

      <section
        aria-labelledby="home-access-heading"
        className="w-full rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6"
      >
        <div className="grid gap-6 md:grid-cols-12 md:items-start">
          <div className="flex flex-col gap-4 md:col-span-7">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h2 id="home-access-heading" className="text-lg font-semibold text-text">
                  Owner access
                </h2>
                {meQ.isSuccess && !signedInOwner ? (
                  <span className="geo-mono rounded border border-border bg-bg/70 px-2 py-0.5 text-[11px] uppercase tracking-wider text-text-muted">
                    {setupIncomplete ? 'Bootstrap open' : 'Bootstrap sealed'}
                  </span>
                ) : null}
              </div>
              <p className="mt-1 text-sm text-text-muted">
                Authenticate with your enrolled passkey, or complete one-time owner setup on a new
                deployment.
              </p>
            </div>

            <div className="flex flex-wrap gap-3">
              <Button asChild className="min-h-11 flex-1 sm:flex-none">
                <Link to={PUBLIC_ROUTES.login}>Sign in</Link>
              </Button>
              {meQ.isPending ? (
                <p role="status" className="inline-flex min-h-11 items-center text-sm text-text-muted">
                  Checking session…
                </p>
              ) : null}
              {setupIncomplete ? (
                <Button asChild variant="secondary" className="min-h-11 flex-1 sm:flex-none">
                  <Link to={PUBLIC_ROUTES.setup}>First-time setup</Link>
                </Button>
              ) : null}
              {showAdminConsole ? (
                <Button asChild variant="secondary" className="min-h-11 flex-1 sm:flex-none">
                  <a href={resolveAdminURL()}>Admin console</a>
                </Button>
              ) : null}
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
