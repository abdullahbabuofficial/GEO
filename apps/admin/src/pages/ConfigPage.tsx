import { SamplePreviewBanner } from '../components/SamplePreviewBanner';
import { AdminDemoPage } from './AdminDemoPage';

export function ConfigPage() {
  return (
    <AdminDemoPage
      title="Config"
      description="Preview of non-secret runtime policy settings."
    >
      <SamplePreviewBanner detail="Settings below are static preview examples, not live runtime configuration." />
      <pre className="overflow-x-auto rounded-geo border border-border bg-surface p-4 font-mono text-xs text-text-muted">
        {`GEO_ENV=development
LIVE_LOCATION_TTL_SECONDS=90
CAMARA_MODE=simulator
REGISTRATION=disabled`}
      </pre>
    </AdminDemoPage>
  );
}
