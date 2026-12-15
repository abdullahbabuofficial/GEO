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
  type AuthAttestation,
  type AuthSetupResponse,
} from '@geo/api-client';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const PASSKEY_INCOMPLETE = 'The passkey was not completed. Try again or use recovery.';
const PASSKEY_HOST =
  'Open this page as localhost to use a passkey. An IP address cannot complete the ceremony.';
const RATE_LIMITED = 'Too many attempts. Wait a moment and try again.';

function failureMessage(err: unknown): string {
  if (isApiClientError(err) && (err.status === 429 || err.code === 'rate_limited')) {
    return RATE_LIMITED;
  }
  if (isApiClientError(err)) return err.message;
  return err instanceof Error ? err.message : PASSKEY_INCOMPLETE;
}

const schema = z.object({
  bootstrapToken: z.string().min(8, 'Bootstrap token required'),
  displayName: z.string().min(2),
});

type Values = z.infer<typeof schema>;

function assertPasskeyHost(rpId: string | undefined): void {
  if (typeof window === 'undefined' || !rpId) return;
  const host = window.location.hostname;
  if (host === rpId || host.endsWith(`.${rpId}`)) return;
  throw new Error(PASSKEY_HOST);
}

function bytesToBase64URL(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let binary = '';
  bytes.forEach((b) => {
    binary += String.fromCharCode(b);
  });
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

function base64URLToBuffer(value: string): ArrayBuffer {
  const pad = value.length % 4 === 0 ? '' : '='.repeat(4 - (value.length % 4));
  const b64 = value.replace(/-/g, '+').replace(/_/g, '/') + pad;
  const bin = atob(b64);
  const buf = new ArrayBuffer(bin.length);
  const out = new Uint8Array(buf);
  for (let i = 0; i < bin.length; i += 1) out[i] = bin.charCodeAt(i);
  return buf;
}

async function createPasskey(displayName: string): Promise<{ ceremony_id: string; attestation: AuthAttestation }> {
  if (typeof window === 'undefined' || !window.PublicKeyCredential) {
    throw new Error(PASSKEY_INCOMPLETE);
  }
  const options = await api.auth.setupOptions({ display_name: displayName });
  assertPasskeyHost(options.rp?.id);
  let cred: PublicKeyCredential | null;
  try {
    cred = (await navigator.credentials.create({
      publicKey: {
        challenge: base64URLToBuffer(options.challenge),
        rp: { name: options.rp.name, id: options.rp.id },
        user: {
          id: base64URLToBuffer(options.user.id),
          name: options.user.name,
          displayName: options.user.displayName,
        },
        pubKeyCredParams: options.pubKeyCredParams.map((param) => ({
          type: 'public-key' as const,
          alg: param.alg,
        })),
        timeout: options.timeout,
        attestation: (options.attestation as AttestationConveyancePreference | undefined) ?? 'none',
      },
    })) as PublicKeyCredential | null;
  } catch {
    throw new Error(PASSKEY_INCOMPLETE);
  }
  if (!cred) throw new Error(PASSKEY_INCOMPLETE);
  const response = cred.response as AuthenticatorAttestationResponse;
  return {
    ceremony_id: options.ceremonyId,
    attestation: {
      id: cred.id,
      rawId: bytesToBase64URL(cred.rawId),
      type: cred.type,
      response: {
        clientDataJSON: bytesToBase64URL(response.clientDataJSON),
        attestationObject: bytesToBase64URL(response.attestationObject),
      },
    },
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
      const passkey = await createPasskey(values.displayName);
      return api.auth.setup({
        bootstrap_token: values.bootstrapToken,
        display_name: values.displayName,
        ceremony_id: passkey.ceremony_id,
        attestation: passkey.attestation,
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
      setSubmitError(failureMessage(err));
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
          {submitError ? (
            <p role="alert" className="text-sm text-critical">
              {submitError}
            </p>
          ) : null}
          <Button type="submit" disabled={setupMut.isPending}>
            {setupMut.isPending ? 'Creating…' : 'Create owner & register passkey'}
          </Button>
          <p className="text-xs text-text-muted">
            Register a passkey on this device. If the prompt is dismissed, setup stays on this page
            and nothing is saved.
          </p>
        </form>
      )}
    </DemoPage>
  );
}
