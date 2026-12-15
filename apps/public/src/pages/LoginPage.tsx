import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { api, isApiClientError } from '@geo/api-client';
import { PUBLIC_ROUTES, resolveUserAppURL } from '@geo/config';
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
  if (isApiClientError(err)) {
    return `${err.message}${err.code ? ` (${err.code})` : ''}`;
  }
  return err instanceof Error ? err.message : PASSKEY_INCOMPLETE;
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

/** localhost RP IDs are not valid on an IP host such as 127.0.0.1. */
function assertPasskeyHost(rpId: string | undefined): void {
  if (typeof window === 'undefined' || !rpId) return;
  const host = window.location.hostname;
  if (host === rpId || host.endsWith(`.${rpId}`)) return;
  throw new Error(PASSKEY_HOST);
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

/** WebAuthn get(). A missing, dismissed, or thrown ceremony does not invent an assertion. */
async function runWebAuthn(options: Record<string, unknown>): Promise<Record<string, unknown>> {
  if (typeof window === 'undefined' || !window.PublicKeyCredential || !options.challenge) {
    throw new Error(PASSKEY_INCOMPLETE);
  }
  assertPasskeyHost(typeof options.rpId === 'string' ? options.rpId : undefined);
  let cred: PublicKeyCredential | null;
  try {
    cred = (await navigator.credentials.get({
      publicKey: toRequestOptions(options),
    })) as PublicKeyCredential | null;
  } catch {
    throw new Error(PASSKEY_INCOMPLETE);
  }
  if (!cred) throw new Error(PASSKEY_INCOMPLETE);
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
      setError(failureMessage(err));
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
        {loginMut.isPending ? 'Waiting for passkey…' : 'Continue with passkey'}
      </Button>
      {status ? <p className="mt-3 text-sm text-text-muted">{status}</p> : null}
      {error ? (
        <p role="alert" className="mt-3 text-sm text-critical">
          {error}
        </p>
      ) : null}
      <p className="mt-4 text-sm text-text-muted">
        Lost access?{' '}
        <Link className="text-accent underline-offset-2 hover:underline" to={PUBLIC_ROUTES.recovery}>
          Account recovery
        </Link>
      </p>
    </DemoPage>
  );
}
