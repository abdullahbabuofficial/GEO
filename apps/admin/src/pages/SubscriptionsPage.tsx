import { useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  isAuthBarrierError,
  type AdminSubscriptionCreateRequest,
} from '@geo/api-client';
import { Button, EmptyState } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { classifyAdminError, formatTimestamp, truncateId } from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

const CAMARA_EVENT_TYPES = [
  {
    value: 'org.camaraproject.geofencing.v0.area-entered',
    label: 'Geofencing — Area entered (v0)',
  },
  {
    value: 'org.camaraproject.geofencing.v0.area-left',
    label: 'Geofencing — Area left (v0)',
  },
  {
    value: 'org.camaraproject.location-verification.v1.verified',
    label: 'Location Verification — Verified (v1)',
  },
  {
    value: 'org.camaraproject.sim-swap.v0.swapped',
    label: 'SIM Swap — Swapped (v0)',
  },
] as const;

function subscriptionStatusClass(status: string): string {
  const normalized = status.toLowerCase();
  if (normalized === 'active') return 'bg-success/15 text-success';
  if (normalized === 'pending' || normalized === 'suspended' || normalized === 'paused') {
    return 'bg-warning/15 text-warning';
  }
  if (normalized === 'deleted' || normalized === 'revoked' || normalized === 'failed') {
    return 'bg-critical/15 text-critical';
  }
  return 'bg-surface-elevated text-text-muted';
}

export function SubscriptionsPage() {
  const queryClient = useQueryClient();

  const [eventType, setEventType] = useState<string>(CAMARA_EVENT_TYPES[0].value);
  const [deviceId, setDeviceId] = useState('');
  const [callbackUrl, setCallbackUrl] = useState('');
  const [formError, setFormError] = useState<string | null>(null);
  const [actionStatus, setActionStatus] = useState<string | null>(null);
  const [revokeError, setRevokeError] = useState<string | null>(null);

  const subsQ = useQuery({
    queryKey: ['admin', 'subscriptions'],
    queryFn: () => api.admin.subscriptions(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const createMut = useMutation({
    mutationFn: (body: AdminSubscriptionCreateRequest) => api.admin.createSubscription(body),
    onSuccess: (created) => {
      setFormError(null);
      setRevokeError(null);
      setDeviceId('');
      setCallbackUrl('');
      setActionStatus(
        created.status === 'active'
          ? `Registered ${created.simulated ? 'Simulated' : 'Provider'} subscription for ${created.event_type}.`
          : `Saved ${created.simulated ? 'Simulated' : 'Provider'} subscription (${created.status}) for ${created.event_type}.`,
      );
      void queryClient.invalidateQueries({ queryKey: ['admin', 'subscriptions'] });
    },
    onError: (err) => {
      setActionStatus(null);
      const info = classifyAdminError(err, {
        authDescription:
          'Creating carrier subscriptions requires an authenticated owner session with fresh hardware passkey verification.',
        fallbackDescription: 'Could not create carrier subscription. Check inputs and try again.',
      });
      setFormError(info.description);
    },
  });

  const revokeMut = useMutation({
    mutationFn: (id: string) => api.admin.deleteSubscription(id),
    onSuccess: (_data, revokedId) => {
      setRevokeError(null);
      setActionStatus(`Revoked subscription ${truncateId(revokedId, 8)}.`);
      void queryClient.invalidateQueries({ queryKey: ['admin', 'subscriptions'] });
    },
    onError: (err) => {
      setActionStatus(null);
      const info = classifyAdminError(err, {
        authDescription:
          'Revoking carrier subscriptions requires fresh hardware passkey verification.',
        fallbackDescription: 'Could not revoke subscription. Try again shortly.',
      });
      setRevokeError(info.description);
    },
  });

  const subscriptions = subsQ.data?.subscriptions ?? [];
  const devices = devicesQ.data?.devices ?? [];
  const deviceLabelById = new Map(devices.map((d) => [d.id, d.label]));
  const hasSimulated = subscriptions.some((sub) => sub.simulated);

  const primaryError = subsQ.error ?? (isAuthBarrierError(devicesQ.error) ? devicesQ.error : null);
  const errorInfo = classifyAdminError(primaryError, {
    authDescription:
      'Carrier subscriptions require an authenticated owner session with a fresh hardware passkey verification.',
    fallbackDescription: 'Could not load carrier subscriptions. Try again shortly.',
  });

  const derivedState =
    isAuthBarrierError(subsQ.error) || isAuthBarrierError(devicesQ.error)
      ? 'error'
      : subsQ.isPending || subsQ.isLoading
        ? 'loading'
        : subsQ.isError
          ? 'error'
          : devicesQ.isError
            ? 'partial'
            : 'active';

  function handleCreate(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setFormError(null);
    setActionStatus(null);

    const trimmedEvent = eventType.trim();
    if (!trimmedEvent) {
      setFormError('Select an event type before creating a subscription.');
      return;
    }

    const trimmedDevice = deviceId.trim();
    const trimmedCallback = callbackUrl.trim();
    if (trimmedCallback) {
      try {
        const parsed = new URL(trimmedCallback);
        if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
          setFormError('Callback URL must use http:// or https://.');
          return;
        }
      } catch {
        setFormError('Enter a valid callback URL (for example https://example.invalid/webhooks/camara).');
        return;
      }
    }

    const body: AdminSubscriptionCreateRequest = {
      event_type: trimmedEvent,
      ...(trimmedDevice ? { device_id: trimmedDevice } : {}),
      ...(trimmedCallback ? { callback_url: trimmedCallback } : {}),
    };
    createMut.mutate(body);
  }

  return (
    <AdminDemoPage
      title="Subscriptions"
      description="Live CAMARA carrier geofencing and verification subscriptions. Simulated and Provider entries are always labeled."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle="No carrier subscriptions"
      emptyDescription="No active CAMARA subscriptions are registered yet. Create one to start monitoring carrier or simulator events."
      partialDescription="Enrolled device labels could not be loaded — subscription controls remain available."
      onRetry={() => {
        void subsQ.refetch();
        void devicesQ.refetch();
      }}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={subsQ.isFetching}
          onClick={() => void subsQ.refetch()}
        >
          {subsQ.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      <section
        aria-labelledby="create-subscription-heading"
        className="rounded-geo border border-border bg-surface p-4"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 id="create-subscription-heading" className="text-sm font-semibold text-text">
              Create subscription
            </h2>
            <p className="mt-0.5 text-xs text-text-muted">
              Register a CAMARA webhook subscription in the active carrier mode.
            </p>
          </div>
        </div>

        <form onSubmit={handleCreate} className="mt-4 grid gap-3 sm:grid-cols-3" noValidate>
          <div className="flex flex-col gap-1.5">
            <label htmlFor="sub-event-type" className="text-xs font-medium text-text">
              Event type
            </label>
            <select
              id="sub-event-type"
              value={eventType}
              onChange={(e) => setEventType(e.target.value)}
              disabled={createMut.isPending}
              className="min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-sm text-text focus:border-accent focus:outline-none"
            >
              {CAMARA_EVENT_TYPES.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </select>
          </div>

          <div className="flex flex-col gap-1.5">
            <label htmlFor="sub-device-id" className="text-xs font-medium text-text">
              Device ID <span className="font-normal text-text-muted">(optional)</span>
            </label>
            <input
              id="sub-device-id"
              type="text"
              list="admin-enrolled-devices"
              value={deviceId}
              onChange={(e) => setDeviceId(e.target.value)}
              placeholder="All enrolled devices"
              aria-describedby="sub-device-hint"
              disabled={createMut.isPending}
              className="geo-mono min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-sm text-text placeholder:font-sans placeholder:text-text-muted focus:border-accent focus:outline-none"
            />
            <datalist id="admin-enrolled-devices">
              {devices.map((device) => (
                <option key={device.id} value={device.id}>
                  {device.label} ({device.platform})
                </option>
              ))}
            </datalist>
            <span id="sub-device-hint" className="text-[11px] text-text-muted">
              Leave blank to subscribe without scoping to one device.
            </span>
          </div>

          <div className="flex flex-col gap-1.5">
            <label htmlFor="sub-callback-url" className="text-xs font-medium text-text">
              Callback URL <span className="font-normal text-text-muted">(optional)</span>
            </label>
            <input
              id="sub-callback-url"
              type="url"
              value={callbackUrl}
              onChange={(e) => setCallbackUrl(e.target.value)}
              placeholder="Server default webhook URL"
              aria-describedby="sub-callback-hint"
              disabled={createMut.isPending}
              className="min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-sm text-text placeholder:text-text-muted focus:border-accent focus:outline-none"
            />
            <span id="sub-callback-hint" className="text-[11px] text-text-muted">
              Optional HTTPS override for webhook delivery.
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-3 sm:col-span-3">
            <Button
              type="submit"
              variant="primary"
              size="md"
              className="min-h-11"
              disabled={createMut.isPending}
            >
              {createMut.isPending ? 'Creating…' : 'Create subscription'}
            </Button>
          </div>
        </form>

        {formError ? (
          <div
            role="alert"
            aria-live="assertive"
            className="mt-3 rounded-geo border border-critical/40 bg-critical/10 px-3 py-2 text-sm text-critical"
          >
            {formError}
          </div>
        ) : null}

        {actionStatus ? (
          <div
            role="status"
            aria-live="polite"
            className="mt-3 rounded-geo border border-success/40 bg-success/10 px-3 py-2 text-sm text-success"
          >
            {actionStatus}
          </div>
        ) : null}
      </section>

      {revokeError ? (
        <div
          role="alert"
          aria-live="assertive"
          className="mt-4 rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm text-critical"
        >
          {revokeError}
        </div>
      ) : null}

      {hasSimulated ? (
        <div
          role="status"
          aria-live="polite"
          className="mt-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-xs text-text"
        >
          <EvidenceModeBadge simulated compact className="mr-2" />
          Subscriptions labeled Simulated target the local CAMARA simulator, not a live mobile
          network carrier.
        </div>
      ) : null}

      <section aria-labelledby="subscriptions-list-heading" className="mt-4">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-xs">
          <h2 id="subscriptions-list-heading" className="text-sm font-semibold text-text">
            Registered subscriptions
          </h2>
          <span className="geo-mono text-text-muted">
            {subscriptions.length} subscription{subscriptions.length === 1 ? '' : 's'}
          </span>
        </div>

        {subscriptions.length === 0 ? (
          <EmptyState
            title="No carrier subscriptions"
            description="No CAMARA subscriptions are currently registered. Use the form above to create a geofencing, location verification, or SIM swap subscription."
          />
        ) : (
          <div className="overflow-x-auto rounded-geo border border-border bg-surface">
            <table className="w-full min-w-[46rem] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-border bg-surface-elevated/60 text-xs uppercase tracking-wide text-text-muted">
                  <th className="px-4 py-2.5 font-medium">Event type</th>
                  <th className="px-4 py-2.5 font-medium">Evidence mode</th>
                  <th className="px-4 py-2.5 font-medium">Device</th>
                  <th className="px-4 py-2.5 font-medium">Status</th>
                  <th className="px-4 py-2.5 font-medium">Created</th>
                  <th className="px-4 py-2.5 text-right font-medium">Action</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {subscriptions.map((sub) => {
                  const isRevoking = revokeMut.isPending && revokeMut.variables === sub.id;
                  const normalizedStatus = sub.status.toLowerCase();
                  const alreadyRevoked =
                    normalizedStatus === 'deleted' || normalizedStatus === 'revoked';
                  const deviceLabel = sub.device_id ? deviceLabelById.get(sub.device_id) : undefined;

                  return (
                    <tr key={sub.id} className="hover:bg-surface-elevated/40">
                      <td className="px-4 py-3 align-top">
                        <div className="geo-mono text-xs font-medium text-text">{sub.event_type}</div>
                        <div className="geo-mono mt-0.5 text-[11px] text-text-muted" title={sub.id}>
                          id: {truncateId(sub.id, 12)}
                          {sub.external_id ? ` · ext: ${truncateId(sub.external_id, 12)}` : ''}
                        </div>
                        {sub.callback_url ? (
                          <div
                            className="mt-0.5 max-w-xs truncate text-[11px] text-text-muted"
                            title={sub.callback_url}
                          >
                            {sub.callback_url}
                          </div>
                        ) : null}
                      </td>
                      <td className="px-4 py-3 align-top">
                        <div className="flex flex-col items-start gap-1">
                          <EvidenceModeBadge simulated={sub.simulated} />
                          <span className="geo-mono text-[11px] text-text-muted">{sub.provider}</span>
                        </div>
                      </td>
                      <td className="px-4 py-3 align-top text-xs">
                        {sub.device_id ? (
                          <div>
                            {deviceLabel ? (
                              <div className="font-medium text-text">{deviceLabel}</div>
                            ) : null}
                            <div className="geo-mono text-[11px] text-text-muted" title={sub.device_id}>
                              {truncateId(sub.device_id, 12)}
                            </div>
                          </div>
                        ) : (
                          <span className="text-text-muted">All / unassigned</span>
                        )}
                      </td>
                      <td className="px-4 py-3 align-top">
                        <span
                          className={`geo-mono inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium ${subscriptionStatusClass(sub.status)}`}
                        >
                          {sub.status}
                        </span>
                      </td>
                      <td
                        className="px-4 py-3 align-top text-xs text-text-muted"
                        title={sub.created_at}
                      >
                        {formatTimestamp(sub.created_at)}
                      </td>
                      <td className="px-4 py-3 text-right align-top">
                        <Button
                          variant="danger"
                          size="md"
                          className="min-h-11"
                          disabled={alreadyRevoked || isRevoking}
                          aria-label={`Revoke subscription ${sub.event_type} (${truncateId(sub.id, 8)})`}
                          onClick={() => {
                            setRevokeError(null);
                            setActionStatus(null);
                            revokeMut.mutate(sub.id);
                          }}
                        >
                          {isRevoking ? 'Revoking…' : alreadyRevoked ? 'Revoked' : 'Revoke'}
                        </Button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </AdminDemoPage>
  );
}
