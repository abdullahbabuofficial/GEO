import { useParams } from 'react-router-dom';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function TripDetailPage() {
  const { id } = useParams();

  return (
    <DemoPage
      title="Trip playback"
      description={`Interactive route for trip ${id ?? ''}. Points exist only because recording was explicit.`}
      emptyTitle="Trip not found"
      emptyDescription="This journey was deleted or never recorded."
    >
      <div className="overflow-hidden rounded-geo border border-border">
        <div className="flex h-56 items-center justify-center bg-[linear-gradient(135deg,#101827,#172235)] text-sm text-text-muted">
          Route playback scrubber · MapLibre
        </div>
        <div className="flex flex-wrap items-center gap-2 border-t border-border bg-surface p-4">
          <Button>Play</Button>
          <Button variant="secondary">Pause</Button>
          <Button variant="secondary">Export</Button>
          <Button variant="danger">Delete trip</Button>
        </div>
      </div>
    </DemoPage>
  );
}
