import { Link } from 'react-router-dom';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function LoginPage() {
  return (
    <DemoPage
      title="Passkey sign-in"
      description="Use a hardware-backed passkey (WebAuthn / FIDO2)."
    >
      <Button
        className="w-full sm:w-auto"
        onClick={() => {
          /* WebAuthn ceremony wired by core-api */
        }}
      >
        Continue with passkey
      </Button>
      <p className="mt-4 text-sm text-text-muted">
        Lost access?{' '}
        <Link className="text-accent underline-offset-2 hover:underline" to={PUBLIC_ROUTES.recovery}>
          Account recovery
        </Link>
      </p>
    </DemoPage>
  );
}
