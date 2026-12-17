import { useRef, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isServiceUnavailable,
  prepareCreationOptions,
  serializeAttestation,
  type AuthSession,
} from '@geo/api-client';
import { resolveAdminURL } from '@geo/config';
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  useToast,
} from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

function describePasskeyError(err: unknown): string {
  if (isServiceUnavailable(err)) {
    return 'Service unavailable. Try again shortly.';
  }
  if (isApiClientError(err)) {
    return err.message || 'Passkey registration failed.';
  }
  if (err instanceof DOMException) {
    if (err.name === 'NotAllowedError') {
      return 'Passkey prompt was cancelled or timed out. Retry when ready.';
    }
    if (err.name === 'InvalidStateError') {
      return 'This authenticator is already registered for your account.';
    }
    if (err.name === 'SecurityError') {
      return 'Origin or relying party check failed. Access GEO Sentinel over HTTPS (such as Tailscale HTTPS or https://localhost:8443).';
    }
    return err.message || 'Authenticator could not create a passkey.';
  }
  return err instanceof Error ? err.message : 'Passkey registration failed.';
}

function formatDate(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? iso : date.toLocaleDateString();
}

function formatDateTime(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? iso : date.toLocaleString();
}

export function SecurityPage() {
  const [params] = useSearchParams();
  const toast = useToast();
  const qc = useQueryClient();
  const [friendlyName, setFriendlyName] = useState('');
  const [ceremonyStatus, setCeremonyStatus] = useState<string | null>(null);
  const [ceremonyError, setCeremonyError] = useState<string | null>(null);
  const [pendingRevoke, setPendingRevoke] = useState<AuthSession | null>(null);
  const revokeTriggerRef = useRef<HTMLButtonElement | null>(null);
  const [revokeError, setRevokeError] = useState<string | null>(null);
  const rebindRequired = params.get('rebind') === '1';

  const credsQ = useQuery({
    queryKey: ['auth', 'credentials'],
    queryFn: () => api.auth.credentials(),
  });
  const sessionsQ = useQuery({
    queryKey: ['auth', 'sessions'],
    queryFn: () => api.auth.sessions(),
  });

  const credentials = credsQ.data?.credentials ?? [];
  const sessions = sessionsQ.data?.sessions ?? [];

  const registerM = useMutation({
    mutationFn: async (label: string) => {
      if (
        typeof window === 'undefined' ||
        !window.PublicKeyCredential ||
        !navigator.credentials?.create
      ) {
        throw new Error(
          'Passkey registration requires a WebAuthn-capable browser in a secure context.',
        );
      }

      setCeremonyError(null);
      setCeremonyStatus('Requesting registration options…');
      const options = await api.auth.registerBegin();

      setCeremonyStatus('Waiting for authenticator to create passkey…');
      const publicKey = prepareCreationOptions(options);
      const cred = (await navigator.credentials.create({
        publicKey,
      })) as PublicKeyCredential | null;

      if (!cred) {
        throw new Error('Passkey registration was cancelled.');
      }

      setCeremonyStatus('Verifying attestation…');
      const attestation = serializeAttestation(cred);
      return api.auth.registerFinish({
        ceremonyId: options.ceremonyId,
        attestation,
        friendlyName: label.trim() || undefined,
      });
    },
    onSuccess: (created) => {
      setCeremonyStatus(null);
      setCeremonyError(null);
      setFriendlyName('');
      toast.push({
        title: 'Passkey registered',
        description: `${created.friendlyName || 'Passkey'} is now active for sign-in and step-up.`,
        tone: 'success',
      });
      void qc.invalidateQueries({ queryKey: ['auth', 'credentials'] });
    },
    onError: (err) => {
      setCeremonyStatus(null);
      const message = describePasskeyError(err);
      setCeremonyError(message);
      toast.push({
        title: isServiceUnavailable(err)
          ? 'Service temporarily unavailable'
          : 'Could not register passkey',
        description: message,
        tone: 'critical',
      });
    },
  });

  const revokeM = useMutation({
    mutationFn: async (session: { id: string; current?: boolean }) => {
      await api.auth.revokeSession(session.id);
      return session;
    },
    onMutate: () => {
      setRevokeError(null);
    },
    onSuccess: (session) => {
      setRevokeError(null);
      setPendingRevoke(null);
      if (session.current) {
        toast.push({
          title: 'Signed out',
          description: 'This session was revoked.',
          tone: 'success',
        });
        window.location.assign('/');
        return;
      }
      void qc.invalidateQueries({ queryKey: ['auth', 'sessions'] });
      toast.push({ title: 'Session revoked', tone: 'success' });
    },
    onError: (err) => {
      const description = isServiceUnavailable(err)
        ? 'Service unavailable. Try again shortly.'
        : isApiClientError(err)
          ? err.message
          : 'Could not revoke session.';
      setRevokeError(description);
      toast.push({
        title: 'Revoke failed',
        description,
        tone: 'critical',
      });
    },
  });

  const logoutM = useMutation({
    mutationFn: () => api.auth.logout(),
    onSuccess: () => {
      toast.push({ title: 'Signed out', tone: 'success' });
      window.location.assign('/');
    },
    onError: (err) => {
      toast.push({
        title: 'Sign out failed',
        description: isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not sign out of this session.',
        tone: 'critical',
      });
    },
  });

  const derivedState = deriveViewState([credsQ, sessionsQ], false);

  return (
    <DemoPage
      title="Security"
      description="Passkeys, sessions, and authorized devices. Admin actions require fresh FIDO2 step-up."
      derivedState={derivedState}
      onRetry={() => {
        void credsQ.refetch();
        void sessionsQ.refetch();
      }}
      emptyTitle="No credentials"
      emptyDescription="Register a passkey to secure this owner account."
    >
      <section className="space-y-3 rounded-geo border border-border bg-surface p-4">
        {rebindRequired && credsQ.isSuccess ? (
          credentials.length === 0 ? (
            <div
              role="alert"
              aria-live="assertive"
              className="rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm"
            >
              <p className="font-medium text-warning">Re-bind a new passkey now</p>
              <p className="mt-1 text-text">
                Account recovery revoked your previous passkeys. Register a new passkey below to
                keep signing in and unlock admin actions.
              </p>
            </div>
          ) : (
            <div
              role="status"
              aria-live="polite"
              className="flex flex-wrap items-center justify-between gap-2 rounded-geo border border-success/40 bg-success/10 px-4 py-3 text-sm"
            >
              <p className="text-text">
                New passkey bound. Sign-in and admin verification are restored.
              </p>
              <a
                href={resolveAdminURL()}
                className="inline-flex min-h-11 items-center font-medium text-accent underline-offset-2 hover:underline"
              >
                Admin console ↗
              </a>
            </div>
          )
        ) : null}
        <h2 className="text-sm font-semibold text-text">Passkeys</h2>
        {credentials.length === 0 ? (
          <p className="text-sm text-text-muted">No registered authenticators yet.</p>
        ) : (
          <ul className="divide-y divide-border text-sm">
            {credentials.map((c) => {
              const displayLabel =
                c.friendly_name || (c as { label?: string }).label || 'Passkey';
              return (
                <li
                  key={c.id}
                  className="flex min-h-11 items-center justify-between gap-3 py-2"
                >
                  <span className="min-w-0 truncate text-text">{displayLabel}</span>
                  <span className="geo-mono shrink-0 tabular-nums text-xs text-text-muted">
                    {formatDate(c.created_at)}
                  </span>
                </li>
              );
            })}
          </ul>
        )}

        <div className="flex flex-col gap-2 pt-1 sm:flex-row sm:items-end">
          <label className="block flex-1 text-xs">
            <span className="text-text-muted">Passkey label (optional)</span>
            <input
              type="text"
              value={friendlyName}
              onChange={(e) => setFriendlyName(e.target.value)}
              placeholder="e.g. Hardware key or Touch ID"
              className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-sm text-text"
              disabled={registerM.isPending}
            />
          </label>
          <Button
            size="md"
            className="min-h-11 shrink-0 whitespace-nowrap"
            onClick={() => registerM.mutate(friendlyName)}
            disabled={registerM.isPending}
          >
            {registerM.isPending ? 'Registering…' : 'Add passkey'}
          </Button>
        </div>

        {ceremonyStatus ? (
          <p role="status" aria-live="polite" className="text-xs text-text-muted">
            {ceremonyStatus}
          </p>
        ) : null}
        {ceremonyError ? (
          <div
            role="alert"
            aria-live="assertive"
            className="rounded-geo border border-critical/40 bg-critical/10 px-3 py-2 text-xs text-critical"
          >
            {ceremonyError}
          </div>
        ) : null}
      </section>

      <section className="mt-4 space-y-3 rounded-geo border border-border bg-surface p-4">
        <h2 className="text-sm font-semibold text-text">Active sessions</h2>
        {sessions.length === 0 ? (
          <p className="text-sm text-text-muted">No active sessions.</p>
        ) : (
          <ul className="divide-y divide-border text-sm">
            {sessions.map((s) => (
              <li
                key={s.id}
                className="flex min-h-11 items-center justify-between gap-3 py-2.5"
              >
                <div className="min-w-0">
                  <p className="text-text">
                    {s.current ? 'This browser' : 'Other session'}
                    {s.step_up_active ? ' · step-up active' : ''}
                  </p>
                  <p className="geo-mono tabular-nums text-xs text-text-muted">
                    expires {formatDateTime(s.expires_at)}
                  </p>
                </div>
                {s.current ? (
                  <span className="inline-flex shrink-0 items-center whitespace-nowrap rounded-md border border-success/30 bg-success/15 px-2.5 py-1 text-xs font-medium text-success">
                    Current
                  </span>
                ) : (
                  <Button
                    variant="ghost"
                    size="md"
                    className="min-h-11 shrink-0 whitespace-nowrap"
                    disabled={revokeM.isPending}
                    onClick={(event) => {
                      revokeTriggerRef.current = event.currentTarget;
                      setRevokeError(null);
                      setPendingRevoke(s);
                    }}
                  >
                    Revoke
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
        <Button
          variant="secondary"
          size="md"
          className="min-h-11 shrink-0 whitespace-nowrap"
          onClick={() => logoutM.mutate()}
          disabled={logoutM.isPending}
        >
          {logoutM.isPending ? 'Signing out…' : 'Sign out'}
        </Button>
      </section>

      <Dialog
        open={pendingRevoke !== null}
        onOpenChange={(open) => {
          if (!open && !revokeM.isPending) {
            setRevokeError(null);
            setPendingRevoke(null);
          }
        }}
      >
        <DialogContent
          onCloseAutoFocus={(event) => {
            const trigger = revokeTriggerRef.current;
            if (trigger && trigger.isConnected && !trigger.disabled) {
              event.preventDefault();
              trigger.focus();
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>Revoke session?</DialogTitle>
            <DialogDescription>
              This session will be signed out immediately and will need a passkey to sign in
              again.
            </DialogDescription>
          </DialogHeader>

          {pendingRevoke ? (
            <div className="space-y-4">
              <div className="rounded-geo border border-border bg-bg p-3 text-xs">
                <p className="font-medium text-text">
                  Other session{pendingRevoke.step_up_active ? ' · step-up active' : ''}
                </p>
                <p className="geo-mono mt-1 tabular-nums text-text-muted">
                  Expires {formatDateTime(pendingRevoke.expires_at)}
                </p>
              </div>

              {revokeError ? (
                <div
                  role="alert"
                  aria-live="assertive"
                  className="rounded-geo border border-critical/40 bg-critical/10 px-3 py-2 text-xs text-critical"
                >
                  {revokeError}
                </div>
              ) : null}

              <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
                <Button
                  variant="secondary"
                  size="md"
                  className="min-h-11 shrink-0 whitespace-nowrap"
                  disabled={revokeM.isPending}
                  onClick={() => {
                    setRevokeError(null);
                    setPendingRevoke(null);
                  }}
                >
                  Cancel
                </Button>
                <Button
                  variant="danger"
                  size="md"
                  className="min-h-11 shrink-0 whitespace-nowrap"
                  disabled={revokeM.isPending}
                  onClick={() =>
                    revokeM.mutate({ id: pendingRevoke.id, current: pendingRevoke.current })
                  }
                >
                  {revokeM.isPending ? 'Revoking…' : 'Confirm revoke'}
                </Button>
              </div>
            </div>
          ) : null}
        </DialogContent>
      </Dialog>
    </DemoPage>
  );
}

