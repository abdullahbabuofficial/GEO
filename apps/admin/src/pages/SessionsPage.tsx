import { DemoPage } from '../components/DemoPage';

export function SessionsPage() {
  return (
    <DemoPage title="Sessions" description="Active owner sessions and step-up windows.">
      <ul className="space-y-2">
        {[
          { id: 'sess_a', device: 'MacBook', age: '12m' },
          { id: 'sess_b', device: 'Pixel', age: '2h' },
        ].map((s) => (
          <li
            key={s.id}
            className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 text-sm"
          >
            <div>
              <p className="text-text">{s.device}</p>
              <p className="font-mono text-xs text-text-muted">{s.id}</p>
            </div>
            <span className="text-text-muted">{s.age}</span>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
