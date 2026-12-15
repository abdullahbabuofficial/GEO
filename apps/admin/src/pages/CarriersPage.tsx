import { AdminDemoPage } from './AdminDemoPage';

export function CarriersPage() {
  return (
    <AdminDemoPage
      title="Carriers"
      description="CAMARA simulator and provider settings. Simulated evidence is always labeled."
    >
      <div className="rounded-geo border border-border bg-surface p-4 text-sm text-text">
        <p>
          Mode: <span className="font-mono text-accent">simulator</span>
        </p>
        <p className="mt-2 text-text-muted">
          Specs pinned: Geofencing 0.6.0 · Location Verification 3.1.0 · SIM Swap 2.2.0 · CAMARA r4.3
        </p>
        <p className="mt-2 text-warning">Provider credentials not configured — sandbox only.</p>
      </div>
    </AdminDemoPage>
  );
}
