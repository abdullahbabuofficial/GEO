import { DemoPage } from '../components/DemoPage';

export function DevicesPage() {
  return (
    <DemoPage title="Devices" description="Privileged device enrollment controls.">
      <ul className="space-y-2">
        {['Field Unit Alpha', 'Courier Bravo', 'Site Charlie'].map((name) => (
          <li
            key={name}
            className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 text-sm"
          >
            <span className="text-text">{name}</span>
            <button type="button" className="text-critical hover:underline">
              Revoke
            </button>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
