import { lazy, Suspense, forwardRef, type ComponentProps, type ReactNode } from 'react';
import type { MapViewHandle } from './MapView';

export type {
  MapViewProps,
  MapViewHandle,
  Map,
  LngLatLike,
  StyleSpecification,
} from './MapView';

const MapView = lazy(() => import('./MapView'));

export type LazyMapViewProps = ComponentProps<typeof MapView> & {
  fallback?: ReactNode;
};

export const LazyMapView = forwardRef<MapViewHandle, LazyMapViewProps>(function LazyMapView(
  { fallback, ...props },
  ref,
) {
  return (
    <Suspense
      fallback={
        fallback ?? (
          <div
            className="flex h-full min-h-[240px] w-full items-center justify-center bg-[var(--surface)] text-sm text-[var(--text-muted)]"
            role="status"
          >
            Loading map…
          </div>
        )
      }
    >
      <MapView ref={ref} {...props} />
    </Suspense>
  );
});
