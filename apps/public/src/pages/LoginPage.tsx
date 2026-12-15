import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { api, isApiClientError } from '@geo/api-client';
import { PUBLIC_ROUTES, resolveUserAppURL } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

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

function toRequestOptions(options: Record<string, unknown>): PublicKeyCredentialRequestOptions {
  const allow = Array.isArray(options.allowCredentials)
    ? (options.allowCredentials as Array<{ id?: string }>).map((cred) => ({
        type: 'public-key' as const,
        id: base64URLToBuffer(String(cred.id ?? '')),
      }))
    : [];
  return {
    challenge: base64URLToBuffer(String(options.challenge ?? '')),
    timeout: typeof options.timeout === 'number' ? options.timeout : undefined,
    rpId: typeof options.rpId === 'string' ? options.rpId : undefined,
    allowCredentials: allow,
    userVerification:
      (options.userVerification as UserVerificationRequirement | undefined) ?? 'preferred',
  };
}

/** WebAuthn get(). A missing authenticator is an error; a scaffold assertion is not sent. */
async function runWebAuthn(options: Record<string, unknown>): Promise<Record<string, unknown>> {
  if (typeof window === 'undefined' || !window.PublicKeyCredential || !options.challenge) {
    throw new Error('This browser cannot use a passkey.');
  }
  const cred = (await navigator.credentials.get({
    publicKey: toRequestOptions(options),
  })) as PublicKeyCredential | null;
  if (!cred) throw new Error('Passkey sign-in was cancelled.');
  const assertion = cred.response as AuthenticatorAssertionResponse;
  return {
    id: cred.id,
    type: cred.type,
    rawId: bytesToBase64URL(cred.rawId),
    response: {
      clientDataJSON: bytesToBase64URL(assertion.clientDataJSON),
      authenticatorData: bytesToBase64URL(assertion.authenticatorData),
      signature: bytesToBase64URL(assertion.signature),
      userHandle: assertion.userHandle ? bytesToBase64URL(assertion.userHandle) : undefined,
    },
  };
}

export function LoginPage() {
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<string | null>(null);

  const loginMut = useMutation({
    mutationFn: async () => {
      setStatus('Requesting login options…');
      const begin = await api.auth.loginBegin({ step_up: false });
      setStatus('Waiting for passkey…');
      const assertion = await runWebAuthn(begin.options);
      setStatus('Verifying…');
      return api.auth.loginFinish({
        ceremonyId: begin.ceremonyId,
        assertion,
      });
    },
    onSuccess: () => {
      setStatus('Signed in');
      window.location.assign(resolveUserAppURL());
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
        <span className="font-mono">/verify</span> with the passkey assertion. A ceremony id alone
        is rejected.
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
