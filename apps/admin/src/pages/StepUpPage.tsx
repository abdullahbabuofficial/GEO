import { useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { api, isApiClientError, isAuthMe } from '@geo/api-client';
import { ADMIN_ROUTES, resolvePublicLoginURL } from '@geo/config';
import { Button, StateView } from '@geo/ui';
import { useAdminStore } from '../store/adminStore';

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
      const assertion = await runWebAuthn(begin.options);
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
      setError(failureMessage(err));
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
          {stepUpMut.isPending ? 'Waiting for passkey…' : 'Verify with passkey'}
        </Button>
        {status ? <p className="mt-3 text-sm text-text-muted">{status}</p> : null}
        {error ? (
          <div className="mt-3 space-y-2">
            <p role="alert" className="text-sm text-critical">
              {error}
            </p>
            <a className="text-sm text-accent underline-offset-2 hover:underline" href={resolvePublicLoginURL()}>
              Open passkey sign-in
            </a>
          </div>
        ) : null}
      </StateView>
    </div>
  );
}
