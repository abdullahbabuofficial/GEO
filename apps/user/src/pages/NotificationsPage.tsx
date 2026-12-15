import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  type ConsentPurpose,
} from '@geo/api-client';
import { Switch, useToast } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const CHANNELS: { purpose: ConsentPurpose; label: string }[] = [
  { purpose: 'notifications', label: 'Master notifications' },
  { purpose: 'notifications_geofence', label: 'Geofence enter/exit' },
  { purpose: 'notifications_trust', label: 'Trust anomalies' },
  { purpose: 'notifications_offline', label: 'Device offline' },
  { purpose: 'notifications_sim', label: 'SIM swap contextual' },
];

export function NotificationsPage() {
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
    },
    onError: (err) => {
      toast.push({
        title: 'Update failed',
        description: isApiClientError(err) ? err.message : 'Could not update preference.',
        tone: 'critical',
      });
    },
  });

  const derivedState = deriveViewState([consentsQ], false);
  const masterOff = byPurpose.get('notifications')?.granted === false;

  return (
    <DemoPage
      title="Notifications"
      description="Private alert preferences. Notification bodies never include raw coordinates."
      derivedState={derivedState}
      onRetry={() => void consentsQ.refetch()}
      emptyTitle="No channels"
      emptyDescription="Enable at least one private notification channel."
    >
      <div className="space-y-4 rounded-geo border border-border bg-surface p-4">
        {CHANNELS.map(({ purpose, label }) => {
          const granted = byPurpose.get(purpose)?.granted ?? false;
          const disabled =
            purpose !== 'notifications' && masterOff && upsertM.variables?.purpose !== purpose;
          return (
            <label
              key={purpose}
              className="flex items-center justify-between gap-4 text-sm text-text"
            >
              <span className={disabled ? 'text-text-muted' : undefined}>{label}</span>
              <Switch
                checked={granted}
                disabled={upsertM.isPending || disabled}
                aria-label={label}
                onCheckedChange={(next) => upsertM.mutate({ purpose, granted: next })}
              />
            </label>
          );
        })}
      </div>
      <p className="mt-3 text-xs text-text-muted">
        Channel toggles persist as consent records. Bodies stay coordinate-free by policy.
      </p>
    </DemoPage>
  );
}
