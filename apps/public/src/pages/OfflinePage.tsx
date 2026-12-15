import { DemoPage } from '../components/DemoPage';

export function OfflinePage() {
  return (
    <DemoPage
      title="Offline"
      description="Network unavailable."
    >
      <div className="rounded-geo border border-warning/40 bg-warning/10 p-4 text-sm">
        <p className="font-medium text-warning">Limited connectivity</p>
        <p className="mt-2 text-text-muted">
          Sign-in and live tracking need a network. Browser background tracking is limited by the
          platform — install the user PWA or native apps for stronger continuity, still not a
          guarantee of continuous coverage.
        </p>
      </div>
    </DemoPage>
  );
}
