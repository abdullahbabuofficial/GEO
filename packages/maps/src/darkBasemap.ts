import type { StyleSpecification } from 'maplibre-gl';

/**
 * Dark basemap placeholder using OSM raster tiles.
 * Replace with self-hosted PMTiles / vector style later — see `pmtiles.ts`.
 */
export const DARK_BASEMAP_STYLE: StyleSpecification = {
  version: 8,
  name: 'geo-sentinel-dark-placeholder',
  metadata: {
    'geo:note': 'Placeholder OSM raster. Plan PMTiles self-host for production.',
  },
  sources: {
    osm: {
      type: 'raster',
      tiles: ['https://tile.openstreetmap.org/{z}/{x}/{y}.png'],
      tileSize: 256,
      attribution: '© OpenStreetMap contributors',
      maxzoom: 19,
    },
  },
  layers: [
    {
      id: 'background',
      type: 'background',
      paint: {
        'background-color': '#080D18',
      },
    },
    {
      id: 'osm',
      type: 'raster',
      source: 'osm',
      paint: {
        'raster-saturation': -0.85,
        'raster-brightness-min': 0.05,
        'raster-brightness-max': 0.55,
        'raster-contrast': 0.1,
        'raster-opacity': 0.9,
      },
    },
  ],
};

/** Blank dark canvas style — useful offline / no network. */
export const BLANK_DARK_STYLE: StyleSpecification = {
  version: 8,
  name: 'geo-sentinel-blank-dark',
  sources: {},
  layers: [
    {
      id: 'background',
      type: 'background',
      paint: { 'background-color': '#080D18' },
    },
  ],
};
