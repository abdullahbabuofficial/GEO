import { useEffect, useRef } from 'react';
import type { Map } from 'maplibre-gl';
import {
  TerraDraw,
  TerraDrawCircleMode,
  TerraDrawSelectMode,
  type GeoJSONStoreFeatures,
} from 'terra-draw';
import { TerraDrawMapLibreGLAdapter } from 'terra-draw-maplibre-gl-adapter';

export type CircleGeofenceDraft = {
  /** Approximate center from circle feature. */
  latitude: number;
  longitude: number;
  /** Estimated radius in meters from feature properties or geometry. */
  radiusMeters: number;
  feature: GeoJSONStoreFeatures;
};

export type GeofenceDrawProps = {
  map: Map | null;
  enabled?: boolean;
  onCircleComplete?: (draft: CircleGeofenceDraft) => void;
};

function estimateRadiusMeters(feature: GeoJSONStoreFeatures): number {
  const props = feature.properties as Record<string, unknown> | undefined;
  if (typeof props?.radiusMeters === 'number') return props.radiusMeters;
  if (typeof props?.radiusInKm === 'number') return props.radiusInKm * 1000;

  const geom = feature.geometry;
  if (geom.type !== 'Polygon' || !geom.coordinates[0]?.length) return 150;
  const ring = geom.coordinates[0] as number[][];
  const [lng0, lat0] = ring[0];
  let sumLat = 0;
  let sumLng = 0;
  for (const [lng, lat] of ring) {
    sumLat += lat;
    sumLng += lng;
  }
  const n = ring.length;
  const cLat = sumLat / n;
  const cLng = sumLng / n;
  const metersPerDegLat = 111_320;
  const metersPerDegLng = 111_320 * Math.cos((cLat * Math.PI) / 180);
  const dLat = (lat0 - cLat) * metersPerDegLat;
  const dLng = (lng0 - cLng) * metersPerDegLng;
  return Math.max(1, Math.sqrt(dLat * dLat + dLng * dLng));
}

function centerOfFeature(feature: GeoJSONStoreFeatures): { latitude: number; longitude: number } {
  const geom = feature.geometry;
  if (geom.type === 'Point') {
    const [longitude, latitude] = geom.coordinates as number[];
    return { latitude, longitude };
  }
  if (geom.type === 'Polygon') {
    const ring = geom.coordinates[0] as number[][];
    let sumLat = 0;
    let sumLng = 0;
    for (const [lng, lat] of ring) {
      sumLat += lat;
      sumLng += lng;
    }
    return { latitude: sumLat / ring.length, longitude: sumLng / ring.length };
  }
  return { latitude: 0, longitude: 0 };
}

/**
 * Attach Terra Draw circle mode to an existing MapLibre map.
 * Returns a dispose function.
 */
export function attachCircleEditor(
  map: Map,
  onCircleComplete?: (draft: CircleGeofenceDraft) => void,
): () => void {
  const draw = new TerraDraw({
    adapter: new TerraDrawMapLibreGLAdapter({ map }),
    modes: [
      new TerraDrawSelectMode(),
      new TerraDrawCircleMode({
        styles: {
          fillColor: '#14B8A6',
          fillOpacity: 0.2,
          outlineColor: '#38BDF8',
          outlineWidth: 2,
        },
      }),
    ],
  });

  draw.start();
  draw.setMode('circle');

  const onFinish = () => {
    const features = draw.getSnapshot();
    const last = features[features.length - 1];
    if (!last || !onCircleComplete) return;
    const center = centerOfFeature(last);
    onCircleComplete({
      ...center,
      radiusMeters: Math.round(estimateRadiusMeters(last)),
      feature: last,
    });
  };

  draw.on('finish', onFinish);

  return () => {
    draw.off('finish', onFinish);
    draw.stop();
  };
}

/**
 * React helper: enables circle drawing when `map` is ready.
 */
export function GeofenceDraw({ map, enabled = true, onCircleComplete }: GeofenceDrawProps) {
  const cbRef = useRef(onCircleComplete);
  cbRef.current = onCircleComplete;

  useEffect(() => {
    if (!map || !enabled) return;
    return attachCircleEditor(map, (draft) => cbRef.current?.(draft));
  }, [map, enabled]);

  return null;
}
