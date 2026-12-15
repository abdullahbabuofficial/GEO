import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function RecoveryPage() {
  return (
    <DemoPage
      title="Recovery"
      description="Recovery requires an approved offline recovery code plus a new passkey."
    >
      <div className="space-y-3">
        <input
          className="w-full rounded-geo border border-border bg-surface px-3 py-2 font-mono text-sm text-text"
          placeholder="Recovery code"
          autoComplete="off"
        />
        <Button variant="secondary">Verify & register new passkey</Button>
      </div>
    </DemoPage>
  );
}
