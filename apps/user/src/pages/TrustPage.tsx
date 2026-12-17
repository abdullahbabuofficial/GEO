import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  type TrustAssessment,
  type TrustSignal,
} from '@geo/api-client';
import { deviceDetailPath } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

type RawTrustAssessment = Partial<TrustAssessment> & {
  score?: unknown;
  reasons?: unknown;
};

function normalizeScore(raw: unknown): number | null {
  if (typeof raw !== 'number' || !Number.isFinite(raw) || raw < 0) return null;
  const pct = raw <= 1 ? raw * 100 : raw;
  return Math.max(0, Math.min(100, Math.round(pct)));
}

function formatTimestamp(iso: unknown): string | null {
  if (typeof iso !== 'string' || !iso.trim()) return null;
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return null;
  return date.toLocaleString();
}

function isCarrierSignal(signal: Partial<TrustSignal>): boolean {
  return (
    signal.source === 'camara' ||
    signal.mode === 'simulator' ||
    signal.mode === 'provider' ||
    signal.label === 'Simulated' ||
    signal.label === 'Provider'
  );
}

function isProviderSignal(signal: Partial<TrustSignal>): boolean {
  if (!isCarrierSignal(signal)) return false;
  if (signal.mode === 'simulator' || signal.label === 'Simulated') return false;
  return signal.mode === 'provider' || signal.label === 'Provider';
}

function getConfidenceBadge(
  confidence: unknown,
  hasTrust: boolean,
  hasLive: boolean,
): { text: string; className: string } {
  const normalized = typeof confidence === 'string' ? confidence.toLowerCase() : '';
  if (normalized === 'high') {
    return {
      text: 'High confidence',
      className: 'border-success/40 bg-success/15 text-success',
    };
  }
  if (normalized === 'medium') {
    return {
      text: 'Medium confidence',
      className: 'border-warning/40 bg-warning/15 text-warning',
    };
  }
  if (normalized === 'low') {
    return {
      text: 'Low confidence',
      className: 'border-critical/40 bg-critical/15 text-critical',
    };
  }
  if (hasTrust) {
    return {
      text: 'Advisory',
      className: 'border-border bg-surface-elevated text-text-muted',
    };
  }
  return {
    text: hasLive ? 'Evidence pending' : 'No assessment',
    className: 'border-border bg-surface-elevated text-text-muted',
  };
}

function getSignalBadge(signal: Partial<TrustSignal>): { text: string; className: string } {
  if (isCarrierSignal(signal)) {
    if (isProviderSignal(signal)) {
      return {
        text: 'Provider',
        className: 'border-accent/40 bg-accent/10 text-accent',
      };
    }
    return {
      text: 'Simulated',
      className: 'border-warning/40 bg-warning/15 text-warning',
    };
  }
  const label =
    typeof signal.label === 'string' && signal.label.trim() ? signal.label.trim() : 'Device';
  return {
    text: label,
    className: 'border-border bg-surface-elevated text-text-muted',
  };
}

export function TrustPage() {
  const [manualRefreshing, setManualRefreshing] = useState(false);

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
  const withTrust = devices.filter((d) => Boolean(d.trust));
  const liveByDevice = new Map((liveQ.data?.points ?? []).map((p) => [p.device_id, p]));

  const derivedState = deriveViewState(
    [devicesQ, liveQ],
    devicesQ.isSuccess && devices.length === 0,
  );

  const handleManualRefresh = () => {
    setManualRefreshing(true);
    void Promise.all([devicesQ.refetch(), liveQ.refetch()]).finally(() => {
      setManualRefreshing(false);
    });
  };

  return (
    <DemoPage
      title="Location trust"
      description="Advisory Location Trust Scores. Missing carrier coverage reduces confidence coverage and never implies spoofing."
      emptyTitle="No assessments"
      emptyDescription="Trust scores appear once enrolled devices report location evidence."
      derivedState={derivedState}
      onRetry={handleManualRefresh}
      partialDescription="Device list loaded; live or trust evidence incomplete."
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11 shrink-0 whitespace-nowrap"
          disabled={manualRefreshing}
          onClick={handleManualRefresh}
        >
          {manualRefreshing ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      <ul className="space-y-3">
        {devices.map((d) => {
          const trust = d.trust as RawTrustAssessment | undefined;
          const live = liveByDevice.get(d.id);
          const signals = (Array.isArray(trust?.signals) ? trust.signals : []).filter(
            (s): s is TrustSignal => Boolean(s && typeof s === 'object'),
          );
          const rawCaveats = Array.isArray(trust?.caveats)
            ? trust.caveats
            : Array.isArray(trust?.reasons)
              ? trust.reasons
              : [];
          const caveats = rawCaveats.filter(
            (c): c is string => typeof c === 'string' && c.trim().length > 0,
          );
          const score = trust
            ? (normalizeScore(trust.aggregate_score) ?? normalizeScore(trust.score))
            : null;
          const confidenceBadge = getConfidenceBadge(
            trust?.confidence,
            Boolean(trust),
            Boolean(live),
          );
          const carrierSignals = signals.filter((s) => isCarrierSignal(s));
          const hasSimulatedCarrier = carrierSignals.some((s) => !isProviderSignal(s));
          const hasProviderCarrier = carrierSignals.some((s) => isProviderSignal(s));
          const assessedAt = formatTimestamp(trust?.assessed_at);

          return (
            <li key={d.id} className="rounded-geo border border-border bg-surface p-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <h2 className="min-w-0">
                  <Link
                    to={deviceDetailPath(d.id)}
                    className="inline-flex min-h-11 min-w-11 items-center gap-1.5 rounded-geo text-base font-semibold text-text transition hover:text-accent"
                  >
                    <span className="truncate">{d.label}</span>
                    <span aria-hidden="true" className="shrink-0 text-sm text-text-muted">
                      →
                    </span>
                  </Link>
                </h2>
                <div className="flex shrink-0 items-baseline gap-1">
                  <span className="sr-only">
                    {score === null
                      ? 'Trust score unavailable'
                      : `Advisory trust score ${score} out of 100`}
                  </span>
                  <span
                    aria-hidden="true"
                    className="geo-mono text-lg font-semibold tabular-nums text-accent"
                  >
                    {score === null ? '—' : score}
                  </span>
                  {score !== null ? (
                    <span
                      aria-hidden="true"
                      className="geo-mono text-xs tabular-nums text-text-muted"
                    >
                      /100
                    </span>
                  ) : null}
                </div>
              </div>

              <div className="mt-1 flex flex-wrap items-center gap-2">
                <span
                  className={`inline-flex shrink-0 items-center whitespace-nowrap rounded-md border px-2 py-0.5 text-xs font-medium ${confidenceBadge.className}`}
                >
                  {confidenceBadge.text}
                </span>
                {hasSimulatedCarrier ? (
                  <span className="geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md border border-warning/40 bg-warning/15 px-2 py-0.5 text-xs font-medium text-warning">
                    Simulated
                  </span>
                ) : null}
                {hasProviderCarrier ? (
                  <span className="geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md border border-accent/40 bg-accent/10 px-2 py-0.5 text-xs font-medium text-accent">
                    Provider
                  </span>
                ) : null}
                {assessedAt ? (
                  <span className="geo-mono tabular-nums text-xs text-text-muted">
                    Assessed {assessedAt}
                  </span>
                ) : null}
              </div>

              {trust ? (
                <div className="mt-3 space-y-3">
                  {signals.length > 0 ? (
                    <div>
                      <p className="text-xs font-medium uppercase tracking-wider text-text-muted">
                        Evidence signals
                      </p>
                      <ul className="mt-2 divide-y divide-border rounded-geo border border-border bg-bg">
                        {signals.map((s, idx) => {
                          const badge = getSignalBadge(s);
                          const signalScore = normalizeScore(s.score);
                          const observed = formatTimestamp(s.observed_at);
                          const summary =
                            typeof s.summary === 'string' && s.summary.trim()
                              ? s.summary
                              : typeof s.source === 'string' && s.source.trim()
                                ? s.source
                                : 'Location evidence signal';

                          return (
                            <li
                              key={`${s.source ?? 'signal'}-${s.observed_at ?? idx}-${idx}`}
                              className="flex flex-wrap items-start justify-between gap-2 px-3 py-2.5 text-sm"
                            >
                              <div className="min-w-0 flex-1 space-y-1">
                                <div className="flex flex-wrap items-center gap-2">
                                  <span
                                    className={`geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md border px-1.5 py-0.5 text-[11px] font-medium ${badge.className}`}
                                  >
                                    {badge.text}
                                  </span>
                                  <span className="text-text">{summary}</span>
                                </div>
                                {observed ? (
                                  <p className="geo-mono tabular-nums text-xs text-text-muted">
                                    Observed {observed}
                                  </p>
                                ) : null}
                              </div>
                              {signalScore !== null ? (
                                <span className="geo-mono shrink-0 tabular-nums text-xs text-text-muted">
                                  {signalScore}/100
                                </span>
                              ) : null}
                            </li>
                          );
                        })}
                      </ul>
                    </div>
                  ) : (
                    <p className="text-sm text-text-muted">
                      No individual evidence signals were reported for this assessment.
                    </p>
                  )}

                  {caveats.length > 0 ? (
                    <div>
                      <p className="text-xs font-medium uppercase tracking-wider text-text-muted">
                        Caveats
                      </p>
                      <ul className="mt-1 list-inside list-disc space-y-1 text-sm text-text-muted">
                        {caveats.map((caveat, idx) => (
                          <li key={`${caveat}-${idx}`}>{caveat}</li>
                        ))}
                      </ul>
                    </div>
                  ) : null}
                </div>
              ) : (
                <p className="mt-3 text-sm tabular-nums text-text-muted">
                  {live
                    ? `Live fix ±${live.accuracy_m != null && Number.isFinite(live.accuracy_m) ? Math.round(live.accuracy_m) : '—'} m · ${live.stale ? 'Stale' : 'Live'}`
                    : 'No trust assessment available yet.'}
                </p>
              )}

              <p className="mt-3 text-xs text-text-muted">
                Advisory assessment only — location evidence is never guaranteed or tamper-proof.
                Carrier evidence from the simulator is labeled{' '}
                <span className="geo-mono font-medium text-warning">Simulated</span> separately from{' '}
                <span className="geo-mono font-medium text-accent">Provider</span> evidence.
              </p>
            </li>
          );
        })}
        {withTrust.length === 0 && devices.length > 0 ? (
          <li className="text-sm text-text-muted">
            Trust assessments appear here once device evidence has been evaluated.
          </li>
        ) : null}
      </ul>
    </DemoPage>
  );
}

