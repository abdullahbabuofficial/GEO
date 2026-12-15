import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function AlertsPage() {
  const qc = useQueryClient();
  const alertsQ = useQuery({
    queryKey: ['alerts'],
    queryFn: () => api.alerts.list(),
  });
  const alerts = alertsQ.data?.alerts ?? [];
  const derivedState = deriveViewState([alertsQ], alertsQ.isSuccess && alerts.length === 0);

  const ackMut = useMutation({
    mutationFn: (id: string) => api.alerts.ack(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['alerts'] }),
  });

  return (
    <DemoPage
      title="Alerts"
      description="Geofence and confidence events."
      emptyTitle="No alerts"
      derivedState={derivedState}
      onRetry={() => void alertsQ.refetch()}
    >
      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {alerts.map((a) => (
          <li key={a.id} className="px-4 py-3">
            <div className="flex items-center justify-between gap-3">
              <p className="font-medium text-text">{a.title}</p>
              <span
                className={
                  a.severity === 'critical' ? 'text-xs text-critical' : 'text-xs text-warning'
                }
              >
                {a.severity}
              </span>
            </div>
            <p className="text-sm text-text-muted">
              {a.body} · {new Date(a.created_at).toLocaleString()}
            </p>
            {!a.acked_at ? (
              <Button
                className="mt-2"
                size="sm"
                variant="secondary"
                disabled={ackMut.isPending}
                onClick={() => ackMut.mutate(a.id)}
              >
                Acknowledge
              </Button>
            ) : (
              <p className="mt-1 text-xs text-success">Acknowledged</p>
            )}
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
