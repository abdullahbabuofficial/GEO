import maplibregl, { type LngLatLike, type Map, type Marker } from 'maplibre-gl';

export type { LngLatLike, Map, Marker };

export function addMarker(
  map: Map,
  lngLat: LngLatLike,
  options?: { color?: string },
): Marker {
  return new maplibregl.Marker({ color: options?.color ?? '#14B8A6' })
    .setLngLat(lngLat)
    .addTo(map);
}
