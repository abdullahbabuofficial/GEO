import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isSetupCompleted,
  type AuthSetupResponse,
} from '@geo/api-client';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  bootstrapToken: z.string().min(8, 'Bootstrap token required'),
  displayName: z.string().min(2),
});

type Values = z.infer<typeof schema>;

async function buildAttestation(): Promise<Record<string, unknown>> {
  if (typeof window !== 'undefined' && window.PublicKeyCredential) {
    try {
      return {
        type: 'public-key',
        scaffold: true,
        clientDataJSON: btoa('geo-sentinel-setup-scaffold'),
        attestedAt: new Date().toISOString(),
      };
    } catch {
      /* fall through */
    }
  }
  return {
    type: 'public-key',
    scaffold: true,
    clientDataJSON: btoa('geo-sentinel-setup-scaffold'),
    attestedAt: new Date().toISOString(),
  };
}

export function SetupPage() {
  const navigate = useNavigate();
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [setupResult, setSetupResult] = useState<AuthSetupResponse | null>(null);

  const meQ = useQuery({
    queryKey: ['auth', 'me'],
    queryFn: () => api.auth.me(),
  });

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema) });

  const setupMut = useMutation({
    mutationFn: async (values: Values) => {
      const attestation = await buildAttestation();
      return api.auth.setup({
        bootstrap_token: values.bootstrapToken,
        display_name: values.displayName,
        attestation,
      });
    },
    onSuccess: (res) => {
      setSetupResult(res);
      void meQ.refetch();
    },
    onError: (err) => {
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
      setSubmitError(isApiClientError(err) ? err.message : 'Setup failed');
    },
  });

  const setupDone = !setupResult && meQ.isSuccess && isSetupCompleted(meQ.data);
  const loading = meQ.isPending || meQ.isLoading;
  const derivedState = loading
    ? 'loading'
    : meQ.isError
      ? deriveViewState([meQ], false)
      : 'active';

  return (
    <DemoPage
      title="Owner setup"
      description="One-time bootstrap. Registration disables after the owner is created."
      derivedState={derivedState}
      onRetry={() => void meQ.refetch()}
      hideSwitcher
    >
      {setupResult ? (
        <div className="space-y-4 rounded-geo border border-border bg-surface p-4">
          <h2 className="text-lg font-semibold text-text">Owner created</h2>
          <p className="text-sm text-text-muted">
            Store these recovery codes offline now. They are shown once and cannot be retrieved
            again.
          </p>
          <ul className="grid gap-2 font-mono text-sm text-text sm:grid-cols-2">
            {setupResult.recoveryCodes.map((code) => (
              <li key={code} className="rounded-geo border border-border bg-bg px-3 py-2">
                {code}
              </li>
            ))}
          </ul>
          <Button onClick={() => navigate(PUBLIC_ROUTES.login)}>Continue to passkey sign-in</Button>
        </div>
      ) : setupDone ? (
        <div className="space-y-4 rounded-geo border border-border bg-surface p-4">
          <h2 className="text-lg font-semibold text-text">Setup already complete</h2>
          <p className="text-sm text-text-muted">
            This deployment already has an owner. Sign in with a passkey or use recovery if you lost
            access.
          </p>
          <div className="flex flex-wrap gap-3">
            <Button asChild>
              <Link to={PUBLIC_ROUTES.login}>Continue to passkey sign-in</Link>
            </Button>
            <Button asChild variant="secondary">
              <Link to={PUBLIC_ROUTES.recovery}>Recovery</Link>
            </Button>
          </div>
        </div>
      ) : (
        <form
          className="space-y-4"
          onSubmit={handleSubmit((values) => {
            setSubmitError(null);
            setupMut.mutate(values);
          })}
        >
          <label className="block text-sm">
            <span className="text-text-muted">Bootstrap token</span>
            <input
              className="mt-1 w-full rounded-geo border border-border bg-surface px-3 py-2 font-mono text-text"
              autoComplete="off"
              {...register('bootstrapToken')}
            />
            {errors.bootstrapToken ? (
              <span className="mt-1 block text-xs text-critical">{errors.bootstrapToken.message}</span>
            ) : null}
          </label>
          <label className="block text-sm">
            <span className="text-text-muted">Display name</span>
            <input
              className="mt-1 w-full rounded-geo border border-border bg-surface px-3 py-2 text-text"
              {...register('displayName')}
            />
          </label>
          {submitError ? <p className="text-sm text-critical">{submitError}</p> : null}
          <Button type="submit" disabled={setupMut.isPending}>
            {setupMut.isPending ? 'Creating…' : 'Create owner & register passkey'}
          </Button>
          <p className="text-xs text-text-muted">
            Posts to <span className="font-mono">POST /api/v1/auth/setup</span> with bootstrap token.
            Passkey attestation is scaffolded until full WebAuthn create options are available.
          </p>
        </form>
      )}
    </DemoPage>
  );
}
