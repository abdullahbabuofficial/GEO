import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  type ConsentPurpose,
} from '@geo/api-client';
import { Switch, useToast } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const PRIVACY_CONSENTS: { purpose: ConsentPurpose; label: string; hint: string }[] = [
  {
    purpose: 'live_tracking',
    label: 'Live tracking',
    hint: 'Volatile Redis points with TTL ≤ 90s; cleared on stop/revoke.',
  },
  {
    purpose: 'trip_recording',
    label: 'Trip recording',
    hint: 'Durable points only after you explicitly start a recording session.',
  },
  {
    purpose: 'camara_enrichment',
    label: 'Carrier enrichment',
    hint: 'Sandbox evidence is labeled Simulated until a real provider is approved.',
  },
];

export function PrivacyPage() {
  const toast = useToast();
  const qc = useQueryClient();
  const consentsQ = useQuery({
    queryKey: ['consents'],
    queryFn: () => api.consents.list(),
  });

  const byPurpose = new Map(
    (consentsQ.data?.consents ?? []).map((c) => [c.purpose, c] as const),
  );

  const upsertM = useMutation({
    mutationFn: (input: { purpose: ConsentPurpose; granted: boolean }) =>
      api.consents.upsert({ purpose: input.purpose, granted: input.granted, version: '1' }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['consents'] });
      toast.push({ title: 'Consent updated', tone: 'success' });
    },
    onError: (err) => {
      toast.push({
        title: 'Update failed',
        description: isApiClientError(err) ? err.message : 'Could not update consent.',
        tone: 'critical',
      });
    },
  });

  const derivedState = deriveViewState([consentsQ], false);

  return (
    <DemoPage
      title="Privacy"
      description="How GEO Sentinel handles location data."
      derivedState={derivedState}
      onRetry={() => void consentsQ.refetch()}
    >
      <div className="space-y-3 text-sm text-text-muted">
        <p>
          Live coordinates exist only in Redis with TTL ≤ 90 seconds and are cleared when tracking
          stops or authorization is revoked.
        </p>
        <p>
          Trip points are stored only after you explicitly start recording. Browser background
          tracking is limited and must not be treated as guaranteed continuous coverage.
        </p>
        <p>
          Carrier evidence from the CAMARA sandbox is labeled{' '}
          <strong className="text-warning">Simulated</strong> until a real provider is approved.
        </p>
      </div>

      <section className="mt-4 space-y-3 rounded-geo border border-border bg-surface p-4">
        <h2 className="text-sm font-semibold text-text">Purpose consents</h2>
        {PRIVACY_CONSENTS.map(({ purpose, label, hint }) => {
          const granted = byPurpose.get(purpose)?.granted ?? false;
          return (
            <div key={purpose} className="flex items-start justify-between gap-4">
              <div>
                <p className="text-sm text-text">{label}</p>
                <p className="text-xs text-text-muted">{hint}</p>
              </div>
              <Switch
                checked={granted}
                disabled={upsertM.isPending}
                aria-label={label}
                onCheckedChange={(next) => upsertM.mutate({ purpose, granted: next })}
              />
            </div>
          );
        })}
      </section>
    </DemoPage>
  );
}
