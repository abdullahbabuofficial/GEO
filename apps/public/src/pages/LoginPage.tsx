import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { api, isApiClientError } from '@geo/api-client';
import { APP_ROUTES, PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

/**
 * WebAuthn get() when PublicKeyCredentialRequestOptions are usable;
 * otherwise posts scaffold assertion to login/verify for clear UX against core-api.
 */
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
    /* fall through to scaffold */
  }
  return {
    type: 'public-key',
    scaffold: true,
    clientDataJSON: btoa('geo-sentinel-login-scaffold'),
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

export function LoginPage() {
  const navigate = useNavigate();
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  const loginMut = useMutation({
    mutationFn: async () => {
      setStatus('Requesting login options…');
      const begin = await api.auth.loginBegin({ step_up: false });
      setStatus('Waiting for passkey…');
      const assertion = await runWebAuthnOrScaffold(begin.options);
      setStatus('Verifying…');
      return api.auth.loginFinish({
        session_challenge_id: begin.session_challenge_id,
        assertion,
      });
    },
    onSuccess: () => {
      setStatus('Signed in');
      // Prefer app shell when available via reverse proxy; fall back to recovery note.
      try {
        window.location.assign(APP_ROUTES.home);
      } catch {
        navigate(PUBLIC_ROUTES.home);
      }
    },
    onError: (err) => {
      setStatus(null);
      setError(
        isApiClientError(err)
          ? `${err.message}${err.code ? ` (${err.code})` : ''}`
          : 'Passkey sign-in failed',
      );
    },
  });

  return (
    <DemoPage
      title="Passkey sign-in"
      description="Use a hardware-backed passkey (WebAuthn / FIDO2)."
      derivedState="active"
      hideSwitcher
    >
      <Button
        className="w-full sm:w-auto"
        disabled={loginMut.isPending}
        onClick={() => {
          setError(null);
          loginMut.mutate();
        }}
      >
        {loginMut.isPending ? 'Signing in…' : 'Continue with passkey'}
      </Button>
      {status ? <p className="mt-3 text-sm text-text-muted">{status}</p> : null}
      {error ? <p className="mt-3 text-sm text-critical">{error}</p> : null}
      <p className="mt-4 text-sm text-text-muted">
        Calls <span className="font-mono">/api/v1/auth/login/options</span> then{' '}
        <span className="font-mono">/verify</span>. If the browser cannot complete WebAuthn, a
        scaffold assertion is sent so the API path is exercisable.
      </p>
      <p className="mt-4 text-sm text-text-muted">
        Lost access?{' '}
        <Link className="text-accent underline-offset-2 hover:underline" to={PUBLIC_ROUTES.recovery}>
          Account recovery
        </Link>
      </p>
    </DemoPage>
  );
}
