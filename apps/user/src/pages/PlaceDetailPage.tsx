import { Link, useParams } from 'react-router-dom';
import { APP_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';
import { mockPlaces } from '../data/mock';

export function PlaceDetailPage() {
  const { placeId } = useParams();
  const place = mockPlaces.find((p) => p.id === placeId) ?? mockPlaces[0];

  return (
    <DemoPage title={place.name} description={`Place ${place.id}`}>
      <div className="space-y-4">
        <dl className="grid gap-3 rounded-geo border border-border bg-surface p-4 sm:grid-cols-2">
          <div>
            <dt className="text-xs text-text-muted">Type</dt>
            <dd className="mt-1 capitalize text-text">{place.type}</dd>
          </div>
          <div>
            <dt className="text-xs text-text-muted">Radius</dt>
            <dd className="mt-1 font-mono text-text">{place.radiusM} m</dd>
          </div>
          <div>
            <dt className="text-xs text-text-muted">Devices inside</dt>
            <dd className="mt-1 font-mono text-accent-2">{place.devicesInside}</dd>
          </div>
        </dl>
        <Button asChild variant="secondary">
          <Link to={APP_ROUTES.places}>Back to places</Link>
        </Button>
      </div>
    </DemoPage>
  );
}
