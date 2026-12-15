import { DemoPage } from '../components/DemoPage';

export function OfflinePage() {
  return (
    <DemoPage
      title="Offline"
      description="You are viewing the installable shell without a network connection."
    >
      <div className="rounded-geo border border-warning/40 bg-warning/10 p-4 text-sm text-text">
        <p className="font-medium text-warning">Limited offline mode</p>
        <p className="mt-2 text-text-muted">
          Cached UI can open, but live positions and carrier corroboration require connectivity.
          Browser background tracking is limited by platform policies — continuous tracking needs
          the native companion apps where available.
        </p>
      </div>
    </DemoPage>
  );
}
