import type { ReactNode } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { useQueryClient } from '@tanstack/react-query';
import { isAuthMe, type AuthMeResult } from '@geo/api-client';
import { ADMIN_ROUTES, resolvePublicLoginURL } from '@geo/config';
import { StateSwitcher, StateView, useDocumentTitle, type ViewState } from '@geo/ui';
import { useViewState } from '../hooks/useViewState';
import { useAdminStore } from '../store/adminStore';

export function AdminDemoPage({
  title,
  description,
  headerActions,
  children,
  derivedState,
  onRetry,
  emptyTitle,
  emptyDescription,
  emptyActionLabel,
  onEmptyAction,
  partialDescription,
  errorTitle,
  errorDescription,
  authBarrier,
  secondaryActionLabel,
  onSecondaryAction,
  hideSwitcher,
}: {
  title: string;
  description?: string;
  headerActions?: ReactNode;
  children: ReactNode;
  derivedState?: ViewState;
  onRetry?: () => void;
  emptyTitle?: string;
  emptyDescription?: string;
  emptyActionLabel?: string;
  onEmptyAction?: () => void;
  partialDescription?: string;
  errorTitle?: string;
  errorDescription?: string;
  authBarrier?: boolean;
  secondaryActionLabel?: string;
  onSecondaryAction?: () => void;
  hideSwitcher?: boolean;
}) {
  useDocumentTitle(title);
  const { state: urlState, setState } = useViewState();
  const [params] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const clearStepUp = useAdminStore((s) => s.clearStepUp);
  const hasOverride = params.has('state');
  const state = hasOverride ? urlState : (derivedState ?? urlState);

  const handleVerifyWithPasskey = () => {
    queryClient.setQueryData<AuthMeResult | undefined>(['auth', 'me'], (prev) => {
      if (prev && isAuthMe(prev)) {
        return { ...prev, step_up_active: false, step_up_expires_at: undefined };
      }
      return prev;
    });
    clearStepUp();
    void queryClient.invalidateQueries({ queryKey: ['auth', 'me'] });
    navigate(ADMIN_ROUTES.stepUp, {
      state: { from: `${location.pathname}${location.search}` },
    });
  };

  const handleSignInWithPasskey = () => {
    queryClient.removeQueries({ queryKey: ['auth', 'me'] });
    clearStepUp();
    window.location.assign(
      resolvePublicLoginURL({
        next: `${location.pathname}${location.search}`,
        reason: 'expired',
      }),
    );
  };

  const isSessionExpired = errorTitle === 'Session expired';
  const needsStepUpRecovery =
    !isSessionExpired && Boolean(authBarrier || errorTitle === 'Verification required');
  const resolvedSecondaryAction =
    onSecondaryAction ??
    (isSessionExpired
      ? handleSignInWithPasskey
      : needsStepUpRecovery
        ? handleVerifyWithPasskey
        : undefined);
  const resolvedSecondaryLabel =
    secondaryActionLabel ??
    (resolvedSecondaryAction
      ? isSessionExpired
        ? 'Sign in with passkey'
        : 'Verify with passkey'
      : undefined);

  return (
    <div className="relative mx-auto flex w-full max-w-5xl flex-col gap-4 p-4 sm:p-6">
      <header className="flex flex-wrap items-start justify-between gap-3 border-b border-border pb-4">
        <div className="min-w-0">
          <p className="geo-mono text-[11px] uppercase tracking-[0.2em] text-critical">
            Administration
          </p>
          <h1 className="mt-1 text-2xl font-semibold text-text">{title}</h1>
          {description ? <p className="mt-1 text-sm text-text-muted">{description}</p> : null}
        </div>
        {headerActions ? (
          <div className="flex w-full shrink-0 flex-wrap items-center gap-2 sm:w-auto">
            {headerActions}
          </div>
        ) : null}
      </header>
      <StateView
        state={state}
        emptyProps={{
          title: emptyTitle ?? `No ${title.toLowerCase()} data`,
          description: emptyDescription ?? 'Nothing to show yet.',
          actionLabel: emptyActionLabel,
          onAction: onEmptyAction,
        }}
        errorProps={{
          title: errorTitle,
          description: errorDescription ?? 'Could not load this view. Try again shortly.',
          onRetry: onRetry ?? (() => setState('active' as ViewState)),
          secondaryActionLabel: resolvedSecondaryLabel,
          onSecondaryAction: resolvedSecondaryAction,
        }}
        partialProps={{
          description: partialDescription ?? 'Partial status — some dependencies are unavailable.',
        }}
        loadingProps={{ rows: 4, label: `Loading ${title}` }}
      >
        {children}
      </StateView>
      {hideSwitcher || !(hasOverride || params.get('demo') === '1') ? null : (
        <StateSwitcher value={state} onChange={setState} />
      )}
    </div>
  );
}
