import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isServiceUnavailable,
  type ConsentPurpose,
} from '@geo/api-client';
import { Switch, useToast } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

const CHANNELS: { purpose: ConsentPurpose; label: string; description: string }[] = [
  {
    purpose: 'notifications',
    label: 'Master notifications',
    description: 'Enable or pause private alert delivery across all channels.',
  },
  {
    purpose: 'notifications_geofence',
    label: 'Geofence enter/exit',
    description: 'Alert when an authorized device crosses a saved place boundary.',
  },
  {
    purpose: 'notifications_trust',
    label: 'Trust anomalies',
    description: 'Alert on advisory confidence drops or unexpected evidence gaps.',
  },
  {
    purpose: 'notifications_offline',
    label: 'Device offline',
    description: 'Alert when a live device stops reporting past its freshness window.',
  },
  {
    purpose: 'notifications_sim',
    label: 'SIM swap contextual',
    description: 'Alert on carrier or Simulated SIM-swap events when enrichment is active.',
  },
];

export function NotificationsPage() {
  const toast = useToast();
  const qc = useQueryClient();
  const [saveError, setSaveError] = useState<string | null>(null);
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
    onMutate: () => {
      setSaveError(null);
    },
    onSuccess: () => {
      setSaveError(null);
      void qc.invalidateQueries({ queryKey: ['consents'] });
    },
    onError: (err) => {
      const description = isServiceUnavailable(err)
        ? 'Service unavailable. Try again shortly.'
        : isApiClientError(err)
          ? err.message
          : 'Could not update preference.';
      setSaveError(description);
      toast.push({
        title: 'Update failed',
        description,
        tone: 'critical',
      });
    },
  });

  const derivedState = deriveViewState([consentsQ], false);
  const masterGranted = byPurpose.get('notifications')?.granted ?? false;
  const masterOff = !masterGranted;

  return (
    <DemoPage
      title="Notifications"
      description="Private alert preferences. Notification bodies never include raw coordinates."
      derivedState={derivedState}
      onRetry={() => void consentsQ.refetch()}
      emptyTitle="No channels"
      emptyDescription="Enable at least one private notification channel."
    >
      {saveError ? (
        <div
          role="alert"
          aria-live="assertive"
          className="mb-4 rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm text-critical"
        >
          {saveError}
        </div>
      ) : null}

      {masterOff ? (
        <div
          role="status"
          aria-live="polite"
          className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-text"
        >
          Master notifications are turned off. Enable{' '}
          <span className="font-medium">Master notifications</span> below to configure individual
          alert channels.
        </div>
      ) : null}

      <div className="divide-y divide-border rounded-geo border border-border bg-surface px-4 py-1">
        {CHANNELS.map(({ purpose, label, description }) => {
          const granted = byPurpose.get(purpose)?.granted ?? false;
          const disabled =
            purpose !== 'notifications' && masterOff && upsertM.variables?.purpose !== purpose;
          return (
            <label
              key={purpose}
              className="flex min-h-11 items-center justify-between gap-4 py-2 text-sm text-text"
            >
              <span className="min-w-0">
                <span className={`block font-medium ${disabled ? 'text-text-muted' : 'text-text'}`}>
                  {label}
                </span>
                <span className="mt-0.5 block text-xs text-text-muted">{description}</span>
              </span>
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

