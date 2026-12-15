import { DemoPage } from '../components/DemoPage';

export function PrivacyPage() {
  return (
    <DemoPage title="Privacy" description="How GEO Sentinel handles location data.">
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
          Carrier evidence from the CAMARA sandbox is labeled <strong className="text-warning">Simulated</strong>{' '}
          until a real provider is approved.
        </p>
      </div>
    </DemoPage>
  );
}
