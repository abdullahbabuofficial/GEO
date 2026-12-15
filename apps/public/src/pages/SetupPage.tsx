import { useState } from 'react';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isOfflineError,
  isRateLimited,
  isServiceUnavailable,
  isSetupCompleted,
  prepareCreationOptions,
  serializeAttestation,
  type AuthSetupResponse,
} from '@geo/api-client';
import { PUBLIC_ROUTES, resolvePostAuthDestination, safeReturnPath } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  bootstrapToken: z.string().trim().min(8, 'Enter your one-time setup token'),
  displayName: z.string().trim().min(2, 'Display name must be at least 2 characters'),
  friendlyName: z
    .string()
    .trim()
    .max(64, 'Passkey label must be 64 characters or fewer')
    .optional(),
});

type Values = z.infer<typeof schema>;

type ErrorState = {
  kind: 'service_unavailable' | 'offline' | 'rate_limited' | 'error';
  message: string;
};

function isNavigatorOffline(): boolean {
  return typeof navigator !== 'undefined' && navigator.onLine === false;
}

function describeSetupError(err: unknown): ErrorState {
  if (isServiceUnavailable(err)) {
    return {
      kind: 'service_unavailable',
      message: 'Service unavailable. Try again shortly.',
    };
  }
  if (isOfflineError(err) || isNavigatorOffline()) {
    return {
      kind: 'offline',
      message: 'Owner setup requires a network connection. Reconnect and try again.',
    };
  }
  if (isRateLimited(err)) {
    return {
      kind: 'rate_limited',
      message: 'Too many setup attempts. Please wait a moment and try again.',
    };
  }
  if (isApiClientError(err)) {
    return {
      kind: 'error',
      message: err.message || 'Owner setup could not be completed.',
    };
  }
  if (err instanceof DOMException) {
    if (err.name === 'NotAllowedError' || err.name === 'AbortError') {
      return {
        kind: 'error',
        message: 'Passkey registration was cancelled or timed out. Try again when ready.',
      };
    }
    if (err.name === 'SecurityError') {
      return {
        kind: 'error',
        message:
          'Origin or relying party check failed. Access GEO Sentinel over HTTPS (such as your Tailscale HTTPS URL or https://localhost:8443).',
      };
    }
    return {
      kind: 'error',
      message: err.message || 'Your authenticator could not create a passkey. Try again.',
    };
  }
  return {
    kind: 'error',
    message: err instanceof Error ? err.message : 'Owner setup could not be completed.',
  };
}

export function SetupPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [submitError, setSubmitError] = useState<ErrorState | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const [setupResult, setSetupResult] = useState<AuthSetupResponse | null>(null);
  const [codesStored, setCodesStored] = useState(false);
  const [copyStatus, setCopyStatus] = useState<string | null>(null);
  const [copyError, setCopyError] = useState<string | null>(null);
  const [showToken, setShowToken] = useState(false);
  const nextSafe = safeReturnPath(params.get('next'));
  const nextQuery = nextSafe ? `?next=${encodeURIComponent(nextSafe)}` : '';
  const destination = resolvePostAuthDestination(nextSafe);
  const insecureContext = typeof window !== 'undefined' && !window.isSecureContext;

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
    retry: false,
  });

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema) });

  const setupMut = useMutation({
    mutationFn: async (values: Values) => {
      if (
        typeof window === 'undefined' ||
        !window.isSecureContext ||
        !window.PublicKeyCredential ||
        !navigator.credentials?.create
      ) {
        throw new Error(
          'Passkey setup requires a passkey-capable browser in a secure HTTPS context.',
        );
      }

      const bootstrapToken = values.bootstrapToken.trim();
      const displayName = values.displayName.trim();
      const friendlyName = values.friendlyName?.trim() || 'Primary passkey';

      setStatus('Preparing passkey setup…');
      const creationOptions = await api.auth.setupOptions({
        bootstrapToken,
        displayName,
      });

      setStatus('Waiting for your passkey authenticator…');
      const publicKey = prepareCreationOptions(creationOptions);
      const cred = (await navigator.credentials.create({
        publicKey,
      })) as PublicKeyCredential | null;

      if (!cred) {
        throw new Error('Passkey creation was cancelled or returned no credential.');
      }

      setStatus('Completing owner setup…');
      const attestation = serializeAttestation(cred);

      return api.auth.setup({
        bootstrapToken,
        ceremonyId: creationOptions.ceremonyId,
        displayName,
        friendlyName,
        attestation,
      });
    },
    onSuccess: (res) => {
      setStatus(null);
      setSubmitError(null);
      setCodesStored(false);
      setCopyStatus(null);
      setCopyError(null);
      setSetupResult(res);
      void meQ.refetch();
    },
    onError: (err) => {
      setStatus(null);
      if (
        isApiClientError(err) &&
        (err.status === 409 ||
          err.code === 'setup_already_completed' ||
          err.code === 'setup_disabled')
      ) {
        void meQ.refetch();
        setSubmitError(null);
        return;
      }
      setSubmitError(describeSetupError(err));
    },
  });

  async function handleCopyCodes() {
    if (!setupResult) return;
    const codes = setupResult.recoveryCodes ?? [];
    try {
      if (!navigator.clipboard?.writeText) {
        throw new Error('Clipboard unavailable');
      }
      await navigator.clipboard.writeText(codes.join('\n'));
      setCopyError(null);
      setCopyStatus('Recovery codes copied.');
    } catch {
      setCopyStatus(null);
      setCopyError(
        'Could not copy automatically. Use Download (.txt) or copy the recovery codes manually.',
      );
    }
  }

  function handleDownloadCodes() {
    if (!setupResult) return;
    const codes = setupResult.recoveryCodes ?? [];
    const content = [
      'GEO Sentinel — Owner Recovery Codes',
      'Store this file offline in a secure location. Each code can be used once.',
      '',
      ...codes,
      '',
    ].join('\n');
    const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    try {
      const link = document.createElement('a');
      link.href = url;
      link.download = 'geo-sentinel-recovery-codes.txt';
      link.rel = 'noopener';
      document.body.appendChild(link);
      link.click();
      link.remove();
      setCopyError(null);
      setCopyStatus('Recovery codes downloaded.');
    } finally {
      URL.revokeObjectURL(url);
    }
  }

  const setupDone = !setupResult && meQ.isSuccess && isSetupCompleted(meQ.data);
  const loading = meQ.isPending || meQ.isLoading;
  const derivedState = setupResult
    ? 'active'
    : loading
      ? 'loading'
      : meQ.isError
        ? deriveViewState([meQ], false)
        : 'active';

  const meErrorTitle = isServiceUnavailable(meQ.error)
    ? 'Service unavailable'
    : isOfflineError(meQ.error) || isNavigatorOffline()
      ? 'Network unavailable'
      : 'Could not check setup status';

  const meErrorDescription = isServiceUnavailable(meQ.error)
    ? 'Service unavailable. Try again shortly.'
    : isOfflineError(meQ.error) || isNavigatorOffline()
      ? 'You appear to be offline. Reconnect to check setup availability and register your passkey.'
      : 'We could not verify whether this deployment is already set up. Try again shortly.';

  const recoveryCodes = setupResult?.recoveryCodes ?? [];

  return (
    <DemoPage
      title="Owner setup"
      description="One-time bootstrap. Registration disables after the owner is created."
      derivedState={derivedState}
      errorTitle={meErrorTitle}
      errorDescription={meErrorDescription}
      onRetry={() => void meQ.refetch()}
      hideSwitcher
    >
      {setupResult ? (
        <section
          aria-labelledby="recovery-codes-heading"
          className="w-full space-y-5 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6"
        >
          <div className="space-y-1">
            <h2 id="recovery-codes-heading" className="text-lg font-semibold text-text">
              Owner created — store your recovery codes
            </h2>
            <p className="text-sm text-text-muted">
              Store these one-time recovery codes offline now. They are shown once and cannot be
              retrieved again.
            </p>
          </div>

          <ul
            aria-label="One-time recovery codes"
            className="grid gap-2 font-mono text-sm text-text sm:grid-cols-2"
          >
            {recoveryCodes.map((code) => (
              <li
                key={code}
                className="select-all break-all rounded-geo border border-border bg-bg px-3 py-2.5"
              >
                {code}
              </li>
            ))}
          </ul>

          <div className="flex flex-wrap gap-3">
            <Button
              type="button"
              variant="secondary"
              className="min-h-11"
              onClick={() => void handleCopyCodes()}
            >
              Copy all
            </Button>
            <Button
              type="button"
              variant="secondary"
              className="min-h-11"
              onClick={handleDownloadCodes}
            >
              Download (.txt)
            </Button>
          </div>

          {copyStatus ? (
            <p role="status" aria-live="polite" className="text-sm font-medium text-success">
              {copyStatus}
            </p>
          ) : null}

          {copyError ? (
            <p role="alert" aria-live="assertive" className="text-sm text-critical">
              {copyError}
            </p>
          ) : null}

          <label
            htmlFor="ack-recovery-codes"
            className="flex min-h-11 w-full cursor-pointer select-none items-center gap-2 rounded-geo border border-border bg-bg/60 pr-4 pl-1 text-sm text-text"
          >
            <span className="relative inline-flex h-11 w-11 shrink-0 items-center justify-center">
              <input
                id="ack-recovery-codes"
                type="checkbox"
                checked={codesStored}
                onChange={(e) => setCodesStored(e.target.checked)}
                className="peer h-11 w-11 cursor-pointer appearance-none rounded-geo bg-transparent"
              />
              <span
                aria-hidden="true"
                className={
                  codesStored
                    ? 'pointer-events-none absolute flex h-5 w-5 items-center justify-center rounded border border-accent bg-accent text-on-accent transition peer-focus-visible:ring-2 peer-focus-visible:ring-accent peer-focus-visible:ring-offset-2 peer-focus-visible:ring-offset-bg'
                    : 'pointer-events-none absolute flex h-5 w-5 items-center justify-center rounded border border-text-muted bg-surface transition peer-hover:border-accent peer-focus-visible:ring-2 peer-focus-visible:ring-accent peer-focus-visible:ring-offset-2 peer-focus-visible:ring-offset-bg'
                }
              >
                {codesStored ? (
                  <svg
                    viewBox="0 0 16 16"
                    fill="none"
                    className="h-3.5 w-3.5"
                    aria-hidden="true"
                  >
                    <path
                      d="M3.5 8.5L6.5 11.5L12.5 4.5"
                      stroke="currentColor"
                      strokeWidth="2.2"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ) : null}
              </span>
            </span>
            <span className="py-2 font-medium text-text">I have stored these codes</span>
          </label>

          <div className="flex flex-wrap items-center gap-3">
            <Button
              type="button"
              className="min-h-11"
              disabled={!codesStored}
              onClick={() => {
                if (setupResult.sessionId) {
                  window.location.assign(destination);
                } else {
                  navigate(`${PUBLIC_ROUTES.login}${nextQuery}`);
                }
              }}
            >
              Continue to GEO Sentinel
            </Button>
          </div>
        </section>
      ) : setupDone ? (
        <section
          aria-labelledby="setup-complete-heading"
          className="w-full space-y-4 rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6"
        >
          <h2 id="setup-complete-heading" className="text-lg font-semibold text-text">
            Setup already complete
          </h2>
          <p className="text-sm text-text-muted">
            This deployment already has an owner. Sign in with your passkey or use account recovery
            if you lost access.
          </p>
          <div className="flex flex-wrap gap-3">
            <Button asChild className="min-h-11">
              <Link to={PUBLIC_ROUTES.login}>Continue to passkey sign-in</Link>
            </Button>
            <Button asChild variant="secondary" className="min-h-11">
              <Link to={PUBLIC_ROUTES.recovery}>Account recovery</Link>
            </Button>
          </div>
        </section>
      ) : (
        <section className="w-full rounded-geo border border-border bg-surface p-5 shadow-panel sm:p-6">
          <form
            className="max-w-xl space-y-4"
            onSubmit={handleSubmit((values) => {
              setSubmitError(null);
              setupMut.mutate(values);
            })}
            noValidate
          >
            {submitError ? (
              <div
                role="alert"
                aria-live="assertive"
                className={
                  submitError.kind === 'service_unavailable' ||
                  submitError.kind === 'offline' ||
                  submitError.kind === 'rate_limited'
                    ? 'rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning'
                    : 'rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm text-critical'
                }
              >
                <p className="font-medium">
                  {submitError.kind === 'service_unavailable'
                    ? 'Service unavailable'
                    : submitError.kind === 'offline'
                      ? 'Network unavailable'
                      : submitError.kind === 'rate_limited'
                        ? 'Too many attempts'
                        : 'Setup could not be completed'}
                </p>
                <p className="mt-1 text-text">{submitError.message}</p>
                {submitError.kind === 'offline' ? (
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

            {insecureContext ? (
              <div
                role="alert"
                aria-live="assertive"
                className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
              >
                <p className="font-medium">Secure HTTPS context required</p>
                <p className="mt-1 text-text">
                  WebAuthn passkey registration requires HTTPS (or localhost). Open GEO Sentinel over
                  Tailscale HTTPS or https://localhost:8443.
                </p>
              </div>
            ) : null}

            <div className="block text-sm">
              <label htmlFor="setup-bootstrap-token" className="text-text-muted">
                One-time setup token
              </label>
              <div className="mt-1 flex items-center gap-2">
                <input
                  id="setup-bootstrap-token"
                  type={showToken ? 'text' : 'password'}
                  className="min-h-11 min-w-0 flex-1 rounded-geo border border-border bg-bg px-3 py-2 font-mono text-text"
                  placeholder="Enter your one-time setup token"
                  autoComplete="off"
                  autoCapitalize="off"
                  spellCheck={false}
                  aria-invalid={Boolean(errors.bootstrapToken)}
                  aria-describedby={errors.bootstrapToken ? 'setup-bootstrap-error' : undefined}
                  {...register('bootstrapToken')}
                />
                <Button
                  type="button"
                  variant="secondary"
                  className="min-h-11 shrink-0 px-3 text-xs"
                  aria-pressed={showToken}
                  onClick={() => setShowToken((v) => !v)}
                >
                  {showToken ? 'Hide' : 'Show'}
                </Button>
              </div>
              {errors.bootstrapToken ? (
                <span id="setup-bootstrap-error" className="mt-1 block text-xs text-critical">
                  {errors.bootstrapToken.message}
                </span>
              ) : null}
            </div>

            <label className="block text-sm">
              <span className="text-text-muted">Display name</span>
              <input
                className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
                placeholder="Owner display name"
                autoComplete="name"
                aria-invalid={Boolean(errors.displayName)}
                aria-describedby={errors.displayName ? 'setup-display-name-error' : undefined}
                {...register('displayName')}
              />
              {errors.displayName ? (
                <span id="setup-display-name-error" className="mt-1 block text-xs text-critical">
                  {errors.displayName.message}
                </span>
              ) : null}
            </label>

            <label className="block text-sm">
              <span className="text-text-muted">Passkey label (optional)</span>
              <input
                className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
                placeholder="Primary passkey (e.g., Touch ID / YubiKey)"
                autoComplete="off"
                aria-invalid={Boolean(errors.friendlyName)}
                aria-describedby={errors.friendlyName ? 'setup-friendly-name-error' : undefined}
                {...register('friendlyName')}
              />
              {errors.friendlyName ? (
                <span id="setup-friendly-name-error" className="mt-1 block text-xs text-critical">
                  {errors.friendlyName.message}
                </span>
              ) : null}
            </label>

            {status ? (
              <p role="status" aria-live="polite" className="text-sm text-text-muted">
                {status}
              </p>
            ) : null}

            <div className="flex flex-wrap items-center gap-3 pt-1">
              <Button
                type="submit"
                className="min-h-11"
                disabled={setupMut.isPending || insecureContext}
              >
                {setupMut.isPending ? 'Creating…' : 'Create owner & register passkey'}
              </Button>
              <Link
                className="inline-flex min-h-11 items-center text-sm text-accent underline-offset-2 hover:underline"
                to={`${PUBLIC_ROUTES.login}${nextQuery}`}
              >
                Already set up? Sign in
              </Link>
            </div>

            <p className="text-xs text-text-muted">
              Enter your one-time setup token and choose a display name, then confirm with your
              passkey authenticator.
            </p>
          </form>
        </section>
      )}
    </DemoPage>
  );
}
