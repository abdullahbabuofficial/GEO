import { Switch } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function NotificationsPage() {
  return (
    <DemoPage
      title="Notifications"
      description="Private alert preferences. Notification bodies never include raw coordinates."
      emptyTitle="No channels"
      emptyDescription="Enable at least one private notification channel."
    >
      <div className="space-y-4 rounded-geo border border-border bg-surface p-4">
        {[
          ['Geofence enter/exit', true],
          ['Trust anomalies', true],
          ['Device offline', false],
          ['SIM swap contextual', false],
        ].map(([label, on]) => (
          <label key={String(label)} className="flex items-center justify-between gap-4 text-sm text-text">
            <span>{label}</span>
            <Switch defaultChecked={Boolean(on)} aria-label={String(label)} />
          </label>
        ))}
      </div>
    </DemoPage>
  );
}
