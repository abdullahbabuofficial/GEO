/**
 * PMTiles self-host hook (Phase 4+).
 *
 * Current basemap: OSM raster via `DARK_BASEMAP_STYLE` in `darkBasemap.ts`.
 * For production, swap the raster source for a self-hosted PMTiles region pack:
 *
 * ```ts
 * import { Protocol } from 'pmtiles';
 * import maplibregl from 'maplibre-gl';
 *
 * const protocol = new Protocol();
 * maplibregl.addProtocol('pmtiles', protocol.tile);
 *
 * // style source:
 * // { type: 'vector', url: 'pmtiles://https://tiles.example/region.pmtiles' }
 * ```
 *
 * Keep attribution and offline region selection owner-controlled; never ship
 * live coordinates into tile caches.
 */
export const PMTILES_HOOK_NOTES =
  'Replace DARK_BASEMAP_STYLE OSM raster with pmtiles:// self-hosted packs when ready.';
