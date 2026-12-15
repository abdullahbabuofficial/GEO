import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function SecurityPage() {
  return (
    <DemoPage
      title="Security"
      description="Passkeys, sessions, and authorized devices. Admin actions require fresh FIDO2 step-up."
      emptyTitle="No credentials"
      emptyDescription="Register a passkey to secure this owner account."
    >
      <section className="space-y-3 rounded-geo border border-border bg-surface p-4">
        <h2 className="text-sm font-semibold text-text">Passkeys</h2>
        <p className="text-sm text-text-muted">1 platform authenticator · 1 security key</p>
        <Button>Add passkey</Button>
      </section>
      <section className="mt-4 space-y-3 rounded-geo border border-border bg-surface p-4">
        <h2 className="text-sm font-semibold text-text">Active sessions</h2>
        <ul className="divide-y divide-border text-sm">
          <li className="flex justify-between py-2">
            <span>This browser</span>
            <Button variant="ghost" size="sm">
              Revoke
            </Button>
          </li>
          <li className="flex justify-between py-2">
            <span>Admin step-up (expired)</span>
            <span className="text-text-muted">—</span>
          </li>
        </ul>
      </section>
    </DemoPage>
  );
}
