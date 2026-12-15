import { Link } from 'react-router-dom';
import { PUBLIC_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function HomePage() {
  return (
    <DemoPage
      title="Private location intelligence"
      description="Owner-only command center. Bootstrap once, then sign in with a passkey."
    >
      <div className="flex flex-wrap gap-3">
        <Button asChild>
          <Link to={PUBLIC_ROUTES.login}>Sign in</Link>
        </Button>
        <Button asChild variant="secondary">
          <Link to={PUBLIC_ROUTES.setup}>First-time setup</Link>
        </Button>
      </div>
      <p className="mt-6 text-xs text-text-muted">
        No public registration. Tracking is never guaranteed or completely tamper-proof.
      </p>
    </DemoPage>
  );
}
