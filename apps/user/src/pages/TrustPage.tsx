import { DemoPage } from '../components/DemoPage';

const assessments = [
  {
    device: 'Pixel 8',
    score: 92,
    status: 'High confidence',
    reasons: ['Fresh fix', 'Accuracy 8m', 'No mock flag'],
    coverage: ['device', 'freshness', 'accuracy'],
  },
  {
    device: 'iPhone 15',
    score: 71,
    status: 'Good confidence',
    reasons: ['Carrier verify pending', 'Accuracy 24m'],
    coverage: ['device', 'freshness', 'accuracy'],
  },
  {
    device: 'PWA session',
    score: null,
    status: 'Unknown',
    reasons: ['Insufficient evidence', 'No network verification'],
    coverage: ['device'],
  },
];

export function TrustPage() {
  return (
    <DemoPage
      title="Location trust"
      description="Explainable Location Trust Scores. Missing carrier coverage never implies spoofing."
      emptyTitle="No assessments"
      emptyDescription="Trust scores appear once enrolled devices report location evidence."
    >
      <ul className="space-y-3">
        {assessments.map((a) => (
          <li key={a.device} className="rounded-geo border border-border bg-surface p-4">
            <div className="flex items-baseline justify-between gap-3">
              <h2 className="font-semibold text-text">{a.device}</h2>
              <span className="geo-mono text-accent">
                {a.score === null ? '—' : a.score}
              </span>
            </div>
            <p className="mt-1 text-sm text-text-muted">{a.status}</p>
            <p className="mt-2 text-xs text-text-muted">
              Coverage: {a.coverage.join(', ')}
            </p>
            <ul className="mt-2 list-inside list-disc text-sm text-text">
              {a.reasons.map((r) => (
                <li key={r}>{r}</li>
              ))}
            </ul>
            <p className="mt-2 text-xs text-warning">
              Simulated carrier evidence is labeled separately from provider evidence.
            </p>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
