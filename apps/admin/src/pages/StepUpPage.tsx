import { useLocation, useNavigate } from 'react-router-dom';
import { ADMIN_ROUTES } from '@geo/config';
import { Button, StateSwitcher, StateView } from '@geo/ui';
import { useViewState } from '../hooks/useViewState';
import { useAdminStore } from '../store/adminStore';

export function StepUpPage() {
  const { state, setState } = useViewState();
  const setStepUpOk = useAdminStore((s) => s.setStepUpOk);
  const navigate = useNavigate();
  const location = useLocation();
  const from = (location.state as { from?: string } | null)?.from ?? ADMIN_ROUTES.home;

  return (
    <div className="relative mx-auto flex min-h-full max-w-md flex-col justify-center gap-4 p-6">
      <div>
        <p className="geo-mono text-[11px] uppercase tracking-[0.22em] text-critical">Step-up required</p>
        <h1 className="mt-2 text-2xl font-semibold text-text">Fresh hardware assertion</h1>
        <p className="mt-2 text-sm text-text-muted">
          Admin actions need a recent hardware-backed passkey ceremony. Session sign-in alone is not
          enough.
        </p>
      </div>

      <StateView
        state={state}
        emptyProps={{
          title: 'No authenticator available',
          description: 'Connect a security key or platform authenticator.',
        }}
        errorProps={{
          title: 'Step-up failed',
          description: 'The authenticator rejected the ceremony.',
          onRetry: () => setState('active'),
        }}
        partialProps={{
          description: 'Authenticator responded; waiting for server confirmation.',
        }}
      >
        <Button
          onClick={() => {
            setStepUpOk(true);
            navigate(from, { replace: true });
          }}
        >
          Verify with passkey
        </Button>
      </StateView>

      <StateSwitcher value={state} onChange={setState} className="bottom-4" />
    </div>
  );
}
