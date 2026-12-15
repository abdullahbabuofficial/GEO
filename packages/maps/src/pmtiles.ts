import type { StyleSpecification } from 'maplibre-gl';
import { DARK_BASEMAP_STYLE, BLANK_DARK_STYLE } from './darkBasemap';

export type PmtilesBasemapOptions = {
  /** Absolute or same-origin URL to a .pmtiles archive (e.g. /tiles/region.pmtiles). */
  url?: string;
  /** Prefer blank canvas when offline / no pack configured. */
  blankFallback?: boolean;
};

let protocolRegistered = false;

/**
 * Register the MapLibre `pmtiles://` protocol once per page.
 * Safe to call repeatedly; no-ops after the first successful registration.
 */
export async function ensurePmtilesProtocol(): Promise<boolean> {
  if (protocolRegistered) return true;
  if (typeof window === 'undefined') return false;
  try {
    const [{ Protocol }, maplibregl] = await Promise.all([
      import('pmtiles'),
      import('maplibre-gl'),
    ]);
    const protocol = new Protocol();
    maplibregl.default.addProtocol('pmtiles', protocol.tile);
    protocolRegistered = true;
    return true;
  } catch {
    return false;
  }
}

/**
 * Build a dark basemap style.
 * When `url` (or `import.meta.env.VITE_PMTILES_URL`) is set and the protocol
 * registers, returns a vector style sourced from that pack. Otherwise falls
 * back to the OSM raster placeholder (or blank).
 */
/** Resolve a pack URL against Vite `BASE_URL` when relative (e.g. `tiles/region.pmtiles`). */
export function resolvePmtilesURL(raw?: string): string {
  const env =
    typeof import.meta !== 'undefined'
      ? (import.meta as ImportMeta & { env?: Record<string, string> }).env
      : undefined;
  const configured = (raw ?? env?.VITE_PMTILES_URL ?? '').trim();
  if (!configured) return '';
  if (/^https?:\/\//i.test(configured) || configured.startsWith('pmtiles://')) {
    return configured;
  }
  const base = (env?.BASE_URL || '/').replace(/\/?$/, '/');
  // Absolute site path: keep as-is (owner must include /app when under nginx).
  if (configured.startsWith('/')) return configured;
  return `${base}${configured.replace(/^\.\//, '')}`;
}

export async function resolveBasemapStyle(
  opts: PmtilesBasemapOptions = {},
): Promise<StyleSpecification> {
  const url = resolvePmtilesURL(opts.url);

  if (!url) {
    return opts.blankFallback ? BLANK_DARK_STYLE : DARK_BASEMAP_STYLE;
  }

  const ok = await ensurePmtilesProtocol();
  if (!ok) {
    return opts.blankFallback ? BLANK_DARK_STYLE : DARK_BASEMAP_STYLE;
  }

  return {
    version: 8,
    name: 'geo-sentinel-pmtiles',
    metadata: {
      'geo:basemap': 'pmtiles',
      'geo:pack_url': url,
    },
    sources: {
      openmaptiles: {
        type: 'vector',
        url: `pmtiles://${url}`,
        attribution: '© OpenMapTiles © OpenStreetMap contributors',
      },
    },
    layers: [
      {
        id: 'background',
        type: 'background',
        paint: { 'background-color': '#080D18' },
      },
      {
        id: 'water',
        type: 'fill',
        source: 'openmaptiles',
        'source-layer': 'water',
        paint: { 'fill-color': '#0B1C2C' },
      },
      {
        id: 'landcover',
        type: 'fill',
        source: 'openmaptiles',
        'source-layer': 'landcover',
        paint: { 'fill-color': '#0E1624', 'fill-opacity': 0.6 },
      },
      {
        id: 'transportation',
        type: 'line',
        source: 'openmaptiles',
        'source-layer': 'transportation',
        paint: {
          'line-color': '#2A3A52',
          'line-width': 1,
        },
      },
      {
        id: 'boundary',
        type: 'line',
        source: 'openmaptiles',
        'source-layer': 'boundary',
        paint: {
          'line-color': '#3A4A62',
          'line-width': 0.8,
          'line-dasharray': [2, 2],
        },
      },
    ],
  };
}

/**
 * Drop a region pack under `apps/user/public/tiles/` (or nginx `/tiles/`) and
 * set `VITE_PMTILES_URL=/tiles/region.pmtiles`. Full country packs are not
 * committed; keep packs owner-hosted and out of git.
 */
export const PMTILES_HOOK_NOTES =
  'Set VITE_PMTILES_URL=/app/tiles/region.pmtiles (prod nginx) or a relative tiles/region.pmtiles (joined with Vite BASE_URL).';
