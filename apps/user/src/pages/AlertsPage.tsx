import { useState } from 'react';
import { motion, useReducedMotion } from 'framer-motion';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isServiceUnavailable,
  type AlertSeverity,
} from '@geo/api-client';
import { Button, EmptyState, useTheme } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';
import { useLiveStream } from '../hooks/useLiveStream';

type AlertStatusFilter = 'all' | 'open' | 'acknowledged';

function severityBadgeClass(severity: AlertSeverity | string): string {
  switch (severity) {
    case 'critical':
      return 'border-critical/30 bg-critical/15 text-critical';
    case 'warning':
      return 'border-warning/30 bg-warning/15 text-warning';
    case 'info':
    default:
      return 'border-accent/30 bg-accent/15 text-accent';
  }
}

export function AlertsPage() {
  const qc = useQueryClient();
  const { reducedMotion } = useTheme();
  const framerReduced = useReducedMotion();
  const suppressMotion = reducedMotion || Boolean(framerReduced);
  const [statusFilter, setStatusFilter] = useState<AlertStatusFilter>('all');
  const [ackError, setAckError] = useState<string | null>(null);

  // Keep live socket connected on AlertsPage so incoming alert.event frames appear immediately.
  useLiveStream(true);

  const alertsQ = useQuery({
    queryKey: ['alerts'],
    queryFn: () => api.alerts.list(),
  });
  const alerts = alertsQ.data?.alerts ?? [];
  const derivedState = deriveViewState([alertsQ], alertsQ.isSuccess && alerts.length === 0);

  const openCount = alerts.filter((a) => !a.acked_at).length;
  const ackedCount = alerts.length - openCount;
  const filteredAlerts =
    statusFilter === 'all'
      ? alerts
      : statusFilter === 'open'
        ? alerts.filter((a) => !a.acked_at)
        : alerts.filter((a) => Boolean(a.acked_at));

  const filterOptions: { id: AlertStatusFilter; label: string; count: number }[] = [
    { id: 'all', label: 'All', count: alerts.length },
    { id: 'open', label: 'Open', count: openCount },
    { id: 'acknowledged', label: 'Acknowledged', count: ackedCount },
  ];

  const ackMut = useMutation({
    mutationFn: (id: string) => api.alerts.ack(id),
    onMutate: () => {
      setAckError(null);
    },
    onSuccess: () => {
      setAckError(null);
      void qc.invalidateQueries({ queryKey: ['alerts'] });
    },
    onError: (err) => {
      setAckError(
        isServiceUnavailable(err)
          ? 'Service unavailable. Try acknowledging again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not acknowledge alert. Please try again.',
      );
    },
  });

  return (
    <DemoPage
      title="Alerts"
      description="Geofence and confidence events."
      emptyTitle="No alerts"
      derivedState={derivedState}
      onRetry={() => void alertsQ.refetch()}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11 shrink-0 whitespace-nowrap"
          disabled={alertsQ.isFetching}
          onClick={() => void alertsQ.refetch()}
        >
          {alertsQ.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      <div
        role="group"
        aria-label="Filter alerts by status"
        className="mb-4 flex flex-wrap items-center gap-2"
      >
        {filterOptions.map((opt) => {
          const isActive = statusFilter === opt.id;
          return (
            <button
              key={opt.id}
              type="button"
              aria-pressed={isActive}
              onClick={() => setStatusFilter(opt.id)}
              className={
                isActive
                  ? 'inline-flex min-h-11 items-center rounded-geo border border-accent bg-accent px-3 py-2 text-xs font-medium tabular-nums text-on-accent transition'
                  : 'inline-flex min-h-11 items-center rounded-geo border border-border bg-surface px-3 py-2 text-xs font-medium tabular-nums text-text-muted transition hover:border-accent/40 hover:text-text'
              }
            >
              {opt.label} ({opt.count})
            </button>
          );
        })}
      </div>

      {ackError ? (
        <div
          role="alert"
          aria-live="assertive"
          className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm text-critical"
        >
          <span>{ackError}</span>
          <Button
            variant="ghost"
            size="md"
            className="min-h-11 shrink-0 whitespace-nowrap text-critical"
            onClick={() => setAckError(null)}
          >
            Dismiss
          </Button>
        </div>
      ) : null}

      {filteredAlerts.length === 0 ? (
        <EmptyState
          title={statusFilter === 'open' ? 'No open alerts' : 'No acknowledged alerts'}
          description={
            statusFilter === 'open'
              ? 'All recorded alerts have been acknowledged.'
              : 'No alerts have been acknowledged yet.'
          }
          actionLabel="Show all alerts"
          onAction={() => setStatusFilter('all')}
        />
      ) : (
        <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
          {filteredAlerts.map((a) => {
            const isAckingThis = ackMut.isPending && ackMut.variables === a.id;
            return (
              <motion.li
                key={a.id}
                initial={suppressMotion ? false : { opacity: 0, y: -6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{ duration: 0.25 }}
                className="px-4 py-3.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className="min-w-0 font-medium text-text">{a.title}</p>
                  <span
                    className={`inline-flex shrink-0 items-center whitespace-nowrap rounded-md border px-2 py-0.5 text-xs font-medium capitalize ${severityBadgeClass(a.severity)}`}
                  >
                    {a.severity}
                  </span>
                </div>
                <p className="mt-1 text-sm tabular-nums text-text-muted">
                  {a.body} ·{' '}
                  {Number.isNaN(new Date(a.created_at).getTime())
                    ? a.created_at
                    : new Date(a.created_at).toLocaleString()}
                </p>
                {!a.acked_at ? (
                  <Button
                    className="mt-3 min-h-11"
                    size="md"
                    variant="secondary"
                    disabled={ackMut.isPending}
                    onClick={() => ackMut.mutate(a.id)}
                  >
                    {isAckingThis ? 'Acknowledging…' : 'Acknowledge'}
                  </Button>
                ) : (
                  <p className="mt-2 text-xs font-medium text-success">Acknowledged</p>
                )}
              </motion.li>
            );
          })}
        </ul>
      )}
    </DemoPage>
  );
}

