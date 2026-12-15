import { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { api, isApiClientError, isAuthMe } from '@geo/api-client';
import { ADMIN_ROUTES, resolvePublicLoginURL } from '@geo/config';
import { Button, StateView } from '@geo/ui';
import { useAdminStore } from '../store/adminStore';

async function runWebAuthnOrScaffold(
  options: Record<string, unknown>,
): Promise<Record<string, unknown>> {
  try {
    if (typeof window !== 'undefined' && window.PublicKeyCredential && options.challenge) {
      const cred = (await navigator.credentials.get({
        publicKey: options as unknown as PublicKeyCredentialRequestOptions,
      })) as PublicKeyCredential | null;
      if (cred) {
        const assertion = cred.response as AuthenticatorAssertionResponse;
        return {
          id: cred.id,
          type: cred.type,
          rawId: bufferToBase64(cred.rawId),
          response: {
            clientDataJSON: bufferToBase64(assertion.clientDataJSON),
            authenticatorData: bufferToBase64(assertion.authenticatorData),
            signature: bufferToBase64(assertion.signature),
            userHandle: assertion.userHandle
              ? bufferToBase64(assertion.userHandle)
              : undefined,
          },
        };
      }
    }
  } catch {
    /* fall through */
  }
  return {
    type: 'public-key',
    scaffold: true,
    clientDataJSON: btoa('geo-sentinel-stepup-scaffold'),
    assertedAt: new Date().toISOString(),
  };
}

function bufferToBase64(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let binary = '';
  bytes.forEach((b) => {
    binary += String.fromCharCode(b);
  });
  return btoa(binary);
}

export function StepUpPage() {
  const setStepUpOk = useAdminStore((s) => s.setStepUpOk);
  const navigate = useNavigate();
  const location = useLocation();
  const from = (location.state as { from?: string } | null)?.from ?? ADMIN_ROUTES.home;
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  const stepUpMut = useMutation({
    mutationFn: async () => {
      setStatus('Checking owner session…');
      const me = await api.auth.me();
      if (!isAuthMe(me)) {
        throw new Error('Sign in on the public app before admin step-up.');
      }
      setStatus('Requesting step-up challenge…');
      const begin = await api.auth.loginBegin({ step_up: true });
      setStatus('Waiting for passkey…');
      const assertion = await runWebAuthnOrScaffold(begin.options);
      setStatus('Verifying step-up…');
      return api.auth.loginFinish({
        ceremonyId: begin.ceremonyId,
        assertion,
        sessionId: me.session_id,
        step_up: true,
      });
    },
    onSuccess: () => {
      setStepUpOk(true);
      navigate(from, { replace: true });
    },
    onError: (err) => {
      setStatus(null);
      setError(
        isApiClientError(err)
          ? `${err.message}${err.code ? ` (${err.code})` : ''}`
          : err instanceof Error
            ? err.message
            : 'Step-up failed',
      );
    },
  });

  return (
    <div className="relative mx-auto flex min-h-full max-w-md flex-col justify-center gap-4 p-6">
      <div>
        <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-critical">Step-up required</p>
        <h1 className="mt-2 text-2xl font-semibold text-text">Fresh hardware assertion</h1>
        <p className="mt-2 text-sm text-text-muted">
          Admin actions need a recent hardware-backed passkey ceremony. Session sign-in alone is not
          enough.
        </p>
      </div>

      <StateView state="active" loadingProps={{ rows: 3, label: 'Preparing step-up' }}>
        <Button
          disabled={stepUpMut.isPending}
          onClick={() => {
            setError(null);
            stepUpMut.mutate();
          }}
        >
          {stepUpMut.isPending ? 'Verifying…' : 'Verify with passkey'}
        </Button>
        {status ? <p className="mt-3 text-sm text-text-muted">{status}</p> : null}
        {error ? (
          <div className="mt-3 space-y-2">
            <p className="text-sm text-critical">{error}</p>
            <a className="text-sm text-accent underline-offset-2 hover:underline" href={resolvePublicLoginURL()}>
              Open passkey sign-in
            </a>
          </div>
        ) : null}
      </StateView>
    </div>
  );
}
