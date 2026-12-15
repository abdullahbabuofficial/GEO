import type { ReactNode } from 'react';
import { EmptyState, type EmptyStateProps } from './EmptyState';
import { ErrorState, type ErrorStateProps } from './ErrorState';
import { LoadingSkeleton, type LoadingSkeletonProps } from './LoadingSkeleton';
import { PartialBanner, type PartialBannerProps } from './PartialBanner';

export type ViewState = 'loading' | 'empty' | 'error' | 'active' | 'partial';

export type StateViewProps = {
  state?: ViewState;
  children: ReactNode;
  loadingProps?: LoadingSkeletonProps;
  emptyProps?: EmptyStateProps;
  errorProps?: ErrorStateProps;
  partialProps?: PartialBannerProps;
};

export function StateView({
  state = 'active',
  children,
  loadingProps,
  emptyProps,
  errorProps,
  partialProps,
}: StateViewProps) {
  if (state === 'loading') {
    return <LoadingSkeleton {...loadingProps} />;
  }
  if (state === 'empty') {
    return <EmptyState {...emptyProps} />;
  }
  if (state === 'error') {
    return <ErrorState {...errorProps} />;
  }
  if (state === 'partial') {
    return (
      <div className="flex flex-col gap-3">
        <PartialBanner {...partialProps} />
        {children}
      </div>
    );
  }
  return <>{children}</>;
}

export const VIEW_STATES: ViewState[] = ['loading', 'empty', 'error', 'active', 'partial'];

export function parseViewState(value: string | null | undefined): ViewState {
  if (value && VIEW_STATES.includes(value as ViewState)) {
    return value as ViewState;
  }
  return 'active';
}
