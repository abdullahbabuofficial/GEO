import type { Feature, Polygon, Position } from 'geojson';

const EARTH_RADIUS_M = 6371008.8;

function destination(
  lon: number,
  lat: number,
  bearingDeg: number,
  distanceM: number,
): Position {
  const δ = distanceM / EARTH_RADIUS_M;
  const θ = (bearingDeg * Math.PI) / 180;
  const φ1 = (lat * Math.PI) / 180;
  const λ1 = (lon * Math.PI) / 180;

  const sinφ1 = Math.sin(φ1);
  const cosφ1 = Math.cos(φ1);
  const sinδ = Math.sin(δ);
  const cosδ = Math.cos(δ);

  const sinφ2 = sinφ1 * cosδ + cosφ1 * sinδ * Math.cos(θ);
  const φ2 = Math.asin(sinφ2);
  const y = Math.sin(θ) * sinδ * cosφ1;
  const x = cosδ - sinφ1 * sinφ2;
  const λ2 = λ1 + Math.atan2(y, x);

  return [((λ2 * 180) / Math.PI + 540) % 360 - 180, (φ2 * 180) / Math.PI];
}

/** Build a GeoJSON polygon approximating an accuracy circle around a point. */
export function accuracyCircle(
  lon: number,
  lat: number,
  radiusM: number,
  steps = 64,
): Feature<Polygon> {
  const ring: Position[] = [];
  for (let i = 0; i <= steps; i += 1) {
    const bearing = (i / steps) * 360;
    ring.push(destination(lon, lat, bearing, radiusM));
  }
  return {
    type: 'Feature',
    properties: { radiusM },
    geometry: {
      type: 'Polygon',
      coordinates: [ring],
    },
  };
}
