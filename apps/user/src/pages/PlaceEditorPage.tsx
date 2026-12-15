import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function PlaceEditorPage() {
  return (
    <DemoPage
      title="New place"
      description="Draw a circle or polygon geofence. Network geofencing supports circles; polygons stay in PostGIS."
      emptyTitle="Editor unavailable"
      emptyDescription="Map tiles or Terra Draw failed to load."
    >
      <div className="overflow-hidden rounded-geo border border-border bg-bg">
        <div className="flex h-64 items-center justify-center bg-[radial-gradient(circle_at_30%_40%,#172235,transparent_55%),linear-gradient(160deg,#080D18,#101827)]">
          <p className="text-sm text-text-muted">Terra Draw canvas · circle / polygon</p>
        </div>
        <div className="space-y-3 border-t border-border bg-surface p-4">
          <label className="block text-sm">
            <span className="text-text-muted">Name</span>
            <input
              className="mt-1 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
              defaultValue="Home"
              aria-label="Place name"
            />
          </label>
          <label className="block text-sm">
            <span className="text-text-muted">Radius (m) for circle</span>
            <input
              type="number"
              className="mt-1 w-full rounded-geo border border-border bg-bg px-3 py-2 font-mono text-text"
              defaultValue={150}
              aria-label="Radius meters"
            />
          </label>
          <label className="block text-sm">
            <span className="text-text-muted">Center lat, lng (keyboard alternative)</span>
            <input
              className="mt-1 w-full rounded-geo border border-border bg-bg px-3 py-2 font-mono text-text"
              defaultValue="37.7749, -122.4194"
              aria-label="Center coordinates"
            />
          </label>
          <div className="flex gap-2">
            <Button>Save place</Button>
            <Button variant="secondary">Cancel</Button>
          </div>
        </div>
      </div>
    </DemoPage>
  );
}
