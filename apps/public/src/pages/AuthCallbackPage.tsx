import { DemoPage } from '../components/DemoPage';

export function AuthCallbackPage() {
  return (
    <DemoPage
      title="Auth callback"
      description="Completing the WebAuthn ceremony."
    >
      <p className="text-sm text-text-muted">
        If this page persists, return to login and retry the passkey prompt.
      </p>
    </DemoPage>
  );
}
