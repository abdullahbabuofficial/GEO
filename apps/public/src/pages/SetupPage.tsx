import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isApiClientError, isAuthMe } from '@geo/api-client';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const schema = z.object({
  bootstrapToken: z.string().min(8, 'Bootstrap token required'),
  displayName: z.string().min(2),
});

type Values = z.infer<typeof schema>;

/**
 * Scaffold attestation: core-api may accept a placeholder object until WebAuthn
 * create() is fully wired. Prefer real PublicKeyCredential when available.
 */
async function buildAttestation(): Promise<Record<string, unknown>> {
  if (typeof window !== 'undefined' && window.PublicKeyCredential) {
    try {
      // Begin ceremony would normally use server options; scaffold posts a typed stub
      // the API can reject/validate until full WebAuthn options endpoint exists for setup.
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
    onSuccess: () => {
      navigate(PUBLIC_ROUTES.login);
    },
    onError: (err) => {
      setSubmitError(isApiClientError(err) ? err.message : 'Setup failed');
    },
  });

  const setupDone =
    meQ.isSuccess &&
    ((isAuthMe(meQ.data) && meQ.data.setup_completed) ||
      (!isAuthMe(meQ.data) && meQ.data.setup_disabled));

  const derivedState = setupDone
    ? 'empty'
    : deriveViewState([meQ], false);

  return (
    <DemoPage
      title="Owner setup"
      description="One-time bootstrap. Registration disables after the owner is created."
      emptyTitle="Setup already complete"
      emptyDescription="This deployment already has an owner. Use recovery if you lost access."
      derivedState={derivedState === 'loading' ? 'loading' : setupDone ? 'empty' : 'active'}
      onRetry={() => void meQ.refetch()}
      hideSwitcher
    >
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
    </DemoPage>
  );
}
