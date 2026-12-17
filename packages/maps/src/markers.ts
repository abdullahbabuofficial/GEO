import maplibregl, { type LngLatLike, type Map, type Marker } from 'maplibre-gl';

export type { LngLatLike, Map, Marker };

export function addMarker(
  map: Map,
  lngLat: LngLatLike,
  options?: { color?: string; label?: string },
): Marker {
  const marker = new maplibregl.Marker({ color: options?.color ?? '#14B8A6' })
    .setLngLat(lngLat)
    .addTo(map);

  const el = marker.getElement?.();
  if (el) {
    el.setAttribute('role', 'img');
    const label = options?.label?.trim();
    if (label) {
      el.setAttribute('aria-label', label);
    } else if (!el.getAttribute('aria-label')?.trim()) {
      el.setAttribute('aria-label', 'Map marker');
    }
  }

  return marker;
}
