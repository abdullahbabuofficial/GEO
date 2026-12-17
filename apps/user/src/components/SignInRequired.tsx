import { useLocation } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, isSetupCompleted } from '@geo/api-client';
import { locationReturnPath, resolvePublicLoginURL, resolvePublicSetupURL } from '@geo/config';
import { Button, SkipLink, useDocumentTitle } from '@geo/ui';

export function SignInRequired({
  title = 'Sign in required',
  description = 'Open the public sign-in page to unlock the command center with your passkey.',
}: {
  title?: string;
  description?: string;
}) {
  useDocumentTitle(title);
  const location = useLocation();
  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });
  const returnPath = locationReturnPath(location);
  const setupDone = meQ.isSuccess && isSetupCompleted(meQ.data);
  const loginHref = resolvePublicLoginURL(returnPath);
  const setupHref = resolvePublicSetupURL(returnPath);

  return (
    <div className="flex min-h-full flex-col">
      <SkipLink />
      <main
        id="main-content"
        tabIndex={-1}
        className="flex flex-1 items-center justify-center p-4 sm:p-6 focus:outline-none"
      >
        <div className="flex w-full max-w-md flex-col gap-4 rounded-geo border border-border bg-surface p-6 shadow-panel">
          <div>
            <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-accent-2">
              GEO Sentinel
            </p>
            <h1 className="mt-2 text-2xl font-semibold tracking-tight text-text">{title}</h1>
          </div>
          <p className="text-sm text-text-muted">{description}</p>
          <div className="flex flex-wrap gap-3 pt-1">
            <Button asChild className="min-h-11">
              <a href={loginHref}>Passkey sign-in</a>
            </Button>
            {setupDone ? null : (
              <Button asChild variant="secondary" className="min-h-11">
                <a href={setupHref}>First-time setup</a>
              </Button>
            )}
          </div>
        </div>
      </main>
    </div>
  );
}
