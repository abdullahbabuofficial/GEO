import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { DemoPage } from '../components/DemoPage';

export function TrustPage() {
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
  });
  const liveQ = useQuery({
    queryKey: ['locations', 'live'],
    queryFn: () => api.locations.live(),
    refetchInterval: 30_000,
  });

  const devices = devicesQ.data?.devices ?? [];
  const withTrust = devices.filter((d) => d.trust);
  const liveByDevice = new Map((liveQ.data?.points ?? []).map((p) => [p.device_id, p]));

  const derivedState = deriveViewState(
    [devicesQ, liveQ],
    devicesQ.isSuccess && devices.length === 0,
  );

  return (
    <DemoPage
      title="Location trust"
      description="Explainable Location Trust Scores. Missing carrier coverage never implies spoofing."
      emptyTitle="No assessments"
      emptyDescription="Trust scores appear once enrolled devices report location evidence."
      derivedState={derivedState}
      onRetry={() => {
        void devicesQ.refetch();
        void liveQ.refetch();
      }}
      partialDescription="Device list loaded; live or trust evidence incomplete."
    >
      <ul className="space-y-3">
        {devices.map((d) => {
          const trust = d.trust;
          const live = liveByDevice.get(d.id);
          const score = trust
            ? Math.round(trust.aggregate_score * 100)
            : null;
          const status = trust
            ? `${trust.confidence} confidence`
            : live
              ? 'Evidence pending'
              : 'Unknown';

          return (
            <li key={d.id} className="rounded-geo border border-border bg-surface p-4">
              <div className="flex items-baseline justify-between gap-3">
                <h2 className="font-semibold text-text">{d.label}</h2>
                <span className="geo-mono text-accent">{score === null ? '—' : score}</span>
              </div>
              <p className="mt-1 text-sm text-text-muted">{status}</p>
              {trust ? (
                <>
                  <p className="mt-2 text-xs text-text-muted">
                    Signals: {trust.signals.map((s) => s.label).join(', ') || 'none'}
                  </p>
                  <ul className="mt-2 list-inside list-disc text-sm text-text">
                    {trust.signals.map((s) => (
                      <li key={`${s.source}-${s.observed_at}`}>
                        {s.summary} ({s.label})
                      </li>
                    ))}
                    {trust.caveats.map((c) => (
                      <li key={c}>{c}</li>
                    ))}
                  </ul>
                </>
              ) : (
                <p className="mt-2 text-sm text-text-muted">
                  {live
                    ? `Live fix ±${live.accuracy_m != null ? Math.round(live.accuracy_m) : '—'}m · stale=${live.stale}`
                    : 'No embedded trust assessment from core-api yet.'}
                </p>
              )}
              <p className="mt-2 text-xs text-warning">
                Simulated carrier evidence is labeled separately from provider evidence.
              </p>
            </li>
          );
        })}
        {withTrust.length === 0 && devices.length > 0 ? (
          <li className="text-sm text-text-muted">
            Advisory trust payloads are optional on devices until confidence service embeds them.
          </li>
        ) : null}
      </ul>
    </DemoPage>
  );
}
