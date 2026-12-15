import { useParams, Link } from 'react-router-dom';
import { APP_ROUTES } from '@geo/config';
import { Button, Switch } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';
import { mockDevices } from '../data/mock';

export function DeviceDetailPage() {
  const { id: deviceId } = useParams();
  const device = mockDevices.find((d) => d.id === deviceId) ?? mockDevices[0];

  return (
    <DemoPage
      title={device.name}
      description={`Device ${device.id}. Live coordinates are never persisted beyond Redis TTL.`}
    >
      <div className="space-y-4">
        <dl className="grid gap-3 rounded-geo border border-border bg-surface p-4 sm:grid-cols-2">
          <div>
            <dt className="text-xs text-text-muted">Status</dt>
            <dd className="mt-1 font-medium capitalize text-text">{device.status}</dd>
          </div>
          <div>
            <dt className="text-xs text-text-muted">Last seen</dt>
            <dd className="mt-1 font-medium text-text">{device.lastSeen}</dd>
          </div>
          <div>
            <dt className="text-xs text-text-muted">Accuracy</dt>
            <dd className="mt-1 font-mono text-text">
              {device.accuracyM ? `±${device.accuracyM} m` : 'n/a'}
            </dd>
          </div>
          <div>
            <dt className="text-xs text-text-muted">Confidence</dt>
            <dd className="mt-1 font-mono text-accent">{(device.confidence * 100).toFixed(0)}%</dd>
          </div>
        </dl>

        <label className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3">
          <span className="text-sm text-text">Allow live tracking</span>
          <Switch defaultChecked={device.status !== 'offline'} />
        </label>

        <Button asChild variant="secondary">
          <Link to={APP_ROUTES.devices}>Back to devices</Link>
        </Button>
      </div>
    </DemoPage>
  );
}
