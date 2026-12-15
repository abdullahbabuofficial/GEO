import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, deriveViewState, isApiClientError } from '@geo/api-client';
import { Button, useToast } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function SecurityPage() {
  const toast = useToast();
  const qc = useQueryClient();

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
    mutationFn: () => api.auth.registerBegin(),
    onSuccess: () => {
      toast.push({
        title: 'Passkey ceremony started',
        description:
          'Registration options issued. Complete the WebAuthn prompt on a physical authenticator when available.',
        tone: 'success',
      });
      void qc.invalidateQueries({ queryKey: ['auth', 'credentials'] });
    },
    onError: (err) => {
      toast.push({
        title: 'Could not start registration',
        description: isApiClientError(err) ? err.message : 'Registration begin failed.',
        tone: 'critical',
      });
    },
  });

  const revokeM = useMutation({
    mutationFn: async (session: { id: string; current?: boolean }) => {
      await api.auth.revokeSession(session.id);
      return session;
    },
    onSuccess: (session) => {
      if (session.current) {
        toast.push({ title: 'Signed out', description: 'This session was revoked.', tone: 'success' });
        window.location.assign('/');
        return;
      }
      void qc.invalidateQueries({ queryKey: ['auth', 'sessions'] });
      toast.push({ title: 'Session revoked', tone: 'success' });
    },
    onError: (err) => {
      toast.push({
        title: 'Revoke failed',
        description: isApiClientError(err) ? err.message : 'Could not revoke session.',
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
        <h2 className="text-sm font-semibold text-text">Passkeys</h2>
        {credentials.length === 0 ? (
          <p className="text-sm text-text-muted">No registered authenticators yet.</p>
        ) : (
          <ul className="divide-y divide-border text-sm">
            {credentials.map((c) => (
              <li key={c.id} className="flex justify-between gap-3 py-2">
                <span className="text-text">{c.friendly_name || 'Passkey'}</span>
                <span className="geo-mono text-xs text-text-muted">
                  {new Date(c.created_at).toLocaleDateString()}
                </span>
              </li>
            ))}
          </ul>
        )}
        <Button onClick={() => registerM.mutate()} disabled={registerM.isPending}>
          {registerM.isPending ? 'Starting…' : 'Add passkey'}
        </Button>
      </section>

      <section className="mt-4 space-y-3 rounded-geo border border-border bg-surface p-4">
        <h2 className="text-sm font-semibold text-text">Active sessions</h2>
        {sessions.length === 0 ? (
          <p className="text-sm text-text-muted">No active sessions.</p>
        ) : (
          <ul className="divide-y divide-border text-sm">
            {sessions.map((s) => (
              <li key={s.id} className="flex items-center justify-between gap-3 py-2">
                <div>
                  <p className="text-text">
                    {s.current ? 'This browser' : 'Other session'}
                    {s.step_up_active ? ' · step-up active' : ''}
                  </p>
                  <p className="geo-mono text-xs text-text-muted">
                    expires {new Date(s.expires_at).toLocaleString()}
                  </p>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={revokeM.isPending}
                  onClick={() => revokeM.mutate({ id: s.id, current: s.current })}
                >
                  {s.current ? 'Sign out' : 'Revoke'}
                </Button>
              </li>
            ))}
          </ul>
        )}
        <Button variant="secondary" onClick={() => logoutM.mutate()} disabled={logoutM.isPending}>
          Sign out
        </Button>
      </section>
    </DemoPage>
  );
}
