import type { StyleSpecification } from 'maplibre-gl';
import { BLANK_DARK_STYLE } from './darkBasemap';

export type PmtilesResolveEnv = {
  VITE_PMTILES_URL?: string;
  BASE_URL?: string;
  /** Page origin. Absolute http(s) pack URLs must match it. */
  origin?: string;
};

export type PmtilesBasemapOptions = {
  /** Absolute same-origin URL or site path to a .pmtiles archive. */
  url?: string;
  env?: PmtilesResolveEnv;
};

/** Hosts that must never become a tile template, even if an origin is spoofed. */
const BLOCKED_TILE_HOSTS = new Set(['tile.openstreetmap.org']);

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

function readDefaultEnv(): PmtilesResolveEnv {
  const meta =
    typeof import.meta !== 'undefined'
      ? (import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env
      : undefined;
  const origin =
    typeof window !== 'undefined' && window.location?.origin && window.location.origin !== 'null'
      ? window.location.origin
      : undefined;
  return {
    VITE_PMTILES_URL: meta?.VITE_PMTILES_URL,
    BASE_URL: meta?.BASE_URL,
    origin,
  };
}

function mergedEnv(override?: PmtilesResolveEnv): PmtilesResolveEnv {
  const base = readDefaultEnv();
  if (!override) return base;
  return {
    VITE_PMTILES_URL: override.VITE_PMTILES_URL ?? base.VITE_PMTILES_URL,
    BASE_URL: override.BASE_URL ?? base.BASE_URL,
    origin: override.origin ?? base.origin,
  };
}

function isBlockedTileHost(value: string): boolean {
  try {
    const parsed = new URL(value, 'http://local.invalid');
    return BLOCKED_TILE_HOSTS.has(parsed.hostname.toLowerCase());
  } catch {
    return false;
  }
}

function isSameOriginHttp(url: string, origin: string | undefined): boolean {
  if (!origin) return false;
  try {
    const parsed = new URL(url);
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return false;
    if (isBlockedTileHost(parsed.href)) return false;
    return parsed.origin === new URL(origin).origin;
  } catch {
    return false;
  }
}

/**
 * Resolve a pack URL against Vite `BASE_URL` when relative (e.g. `tiles/region.pmtiles`).
 * Returns '' when unset, cross-origin, or a blocked tile host.
 */
export function resolvePmtilesURL(raw?: string, env?: PmtilesResolveEnv): string {
  const resolved = mergedEnv(env);
  const configured = (raw ?? resolved.VITE_PMTILES_URL ?? '').trim();
  if (!configured) return '';

  const bare = configured.replace(/^pmtiles:\/\//i, '');
  if (isBlockedTileHost(bare)) return '';

  if (/^[a-z][a-z0-9+.-]*:/i.test(bare) || bare.startsWith('//')) {
    if (!isSameOriginHttp(bare, resolved.origin)) return '';
    return bare;
  }

  // Site-absolute path stays same-origin. The owner includes /app when nginx serves that base.
  if (bare.startsWith('/')) return bare;

  const base = (resolved.BASE_URL || '/').replace(/\/?$/, '/');
  return `${base}${bare.replace(/^\.\//, '')}`;
}

function pmtilesStyle(url: string): StyleSpecification {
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
 * Dark basemap style.
 * A same-origin PMTiles URL yields a vector style. Anything else, including an
 * unset URL or a failed protocol, is the blank canvas. No OSM raster template.
 */
export async function resolveBasemapStyle(
  opts: PmtilesBasemapOptions = {},
): Promise<StyleSpecification> {
  const url = resolvePmtilesURL(opts.url, opts.env);
  if (!url) return BLANK_DARK_STYLE;

  const ok = await ensurePmtilesProtocol();
  if (!ok) return BLANK_DARK_STYLE;

  return pmtilesStyle(url);
}

/**
 * Drop a region pack under `apps/user/public/tiles/` (or nginx `/app/tiles/`) and
 * set `VITE_PMTILES_URL`. Full country packs are not committed.
 */
export const PMTILES_HOOK_NOTES =
  'Set VITE_PMTILES_URL=/app/tiles/region.pmtiles (prod nginx) or a relative tiles/region.pmtiles (joined with Vite BASE_URL). Cross-origin URLs are ignored and the map stays blank.';
