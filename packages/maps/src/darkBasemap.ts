import type { StyleSpecification } from 'maplibre-gl';

/**
 * Blank dark canvas. No tile sources, so painting the map does not call a tile host.
 */
export const BLANK_DARK_STYLE: StyleSpecification = {
  version: 8,
  name: 'geo-sentinel-blank-dark',
  metadata: {
    'geo:basemap': 'blank',
  },
  sources: {},
  layers: [
    {
      id: 'background',
      type: 'background',
      paint: { 'background-color': '#080D18' },
    },
  ],
};

/**
 * Default runtime basemap. Same object as the blank canvas.
 * OSM raster is not a fallback and is not a style the apps import.
 */
export const DARK_BASEMAP_STYLE: StyleSpecification = BLANK_DARK_STYLE;
