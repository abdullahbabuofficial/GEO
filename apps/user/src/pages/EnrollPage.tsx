import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function EnrollPage() {
  return (
    <DemoPage
      title="Enroll device"
      description="Generate an expiring QR enrollment. Confirmation must happen on the device being enrolled."
      emptyTitle="Enrollment disabled"
      emptyDescription="Owner setup is incomplete or enrollment is locked."
    >
      <div className="rounded-geo border border-border bg-surface p-6">
        <div className="mx-auto flex h-48 w-48 items-center justify-center rounded-geo border border-dashed border-accent/40 bg-bg font-mono text-xs text-text-muted">
          QR · expires 5m
        </div>
        <p className="mt-4 text-sm text-text-muted">
          Scan with the GEO Sentinel agent on the target phone. Tracking never starts silently.
        </p>
        <div className="mt-4 flex flex-wrap gap-2">
          <Button>Refresh code</Button>
          <Button variant="secondary">Copy token</Button>
        </div>
      </div>
    </DemoPage>
  );
}
