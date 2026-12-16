/** Shared route constants for GEO Sentinel web surfaces. */

export const PUBLIC_ROUTES = {
  home: '/',
  setup: '/setup',
  login: '/login',
  recovery: '/recovery',
  authCallback: '/auth/callback',
  offline: '/offline',
} as const;

export const APP_ROUTES = {
  home: '/app',
  map: '/app/map',
  devices: '/app/devices',
  deviceDetail: '/app/devices/:id',
  enroll: '/app/enroll',
  places: '/app/places',
  placesNew: '/app/places/new',
  placeDetail: '/app/places/:id',
  alerts: '/app/alerts',
  trust: '/app/trust',
  trips: '/app/trips',
  tripDetail: '/app/trips/:id',
  notifications: '/app/notifications',
  settings: '/app/settings',
  privacy: '/app/privacy',
  security: '/app/security',
  more: '/app/more',
  offline: '/app/offline',
} as const;

export const ADMIN_ROUTES = {
  home: '/admin',
  health: '/admin/health',
  carriers: '/admin/carriers',
  subscriptions: '/admin/subscriptions',
  events: '/admin/events',
  metrics: '/admin/metrics',
  audit: '/admin/audit',
  backups: '/admin/backups',
  config: '/admin/config',
  stepUp: '/admin/step-up',
} as const;

export type PublicRoute = (typeof PUBLIC_ROUTES)[keyof typeof PUBLIC_ROUTES];
export type AppRoute = (typeof APP_ROUTES)[keyof typeof APP_ROUTES];
export type AdminRoute = (typeof ADMIN_ROUTES)[keyof typeof ADMIN_ROUTES];

export const APP_NAV = [
  { id: 'home', label: 'Home', path: APP_ROUTES.home, icon: 'home' },
  { id: 'map', label: 'Map', path: APP_ROUTES.map, icon: 'map' },
  { id: 'devices', label: 'Devices', path: APP_ROUTES.devices, icon: 'devices' },
  { id: 'places', label: 'Places', path: APP_ROUTES.places, icon: 'places' },
  { id: 'more', label: 'More', path: APP_ROUTES.more, icon: 'more' },
] as const;

export const ADMIN_LIVE_NAV = [
  { id: 'overview', label: 'Overview', path: ADMIN_ROUTES.home },
  { id: 'health', label: 'Health', path: ADMIN_ROUTES.health },
  { id: 'carriers', label: 'Carriers', path: ADMIN_ROUTES.carriers },
  { id: 'subscriptions', label: 'Subscriptions', path: ADMIN_ROUTES.subscriptions },
  { id: 'events', label: 'Events', path: ADMIN_ROUTES.events },
  { id: 'metrics', label: 'Metrics', path: ADMIN_ROUTES.metrics },
  { id: 'audit', label: 'Audit', path: ADMIN_ROUTES.audit },
  { id: 'backups', label: 'Backups', path: ADMIN_ROUTES.backups },
  { id: 'config', label: 'Config', path: ADMIN_ROUTES.config },
] as const;

/** All admin sections are now backed by live API endpoints. Retained for compatibility. */
export const ADMIN_SAMPLE_NAV = [] as const;

/** Primary admin navigation renders all 9 live API-backed sections. */
export const ADMIN_NAV = [...ADMIN_LIVE_NAV] as const;

export function deviceDetailPath(deviceId: string): string {
  return `/app/devices/${encodeURIComponent(deviceId)}`;
}

export function placeDetailPath(placeId: string): string {
  return `/app/places/${encodeURIComponent(placeId)}`;
}

export function tripDetailPath(tripId: string): string {
  return `/app/trips/${encodeURIComponent(tripId)}`;
}

/** Current in-app location, including query and hash, for post-auth `next`. */
export function locationReturnPath(location: {
  pathname: string;
  search?: string;
  hash?: string;
}): string {
  return `${location.pathname}${location.search ?? ''}${location.hash ?? ''}`;
}

/**
 * True when a resolved post-auth URL's pathname is the admin console.
 * Query and hash stay on the URL and do not change the surface.
 */
export function isAdminDestination(url: string): boolean {
  try {
    const { pathname } = new URL(url, 'https://geo.local');
    return pathname === ADMIN_ROUTES.home || pathname.startsWith(`${ADMIN_ROUTES.home}/`);
  } catch {
    return false;
  }
}

function readPublicEnv(key: 'VITE_PUBLIC_URL' | 'VITE_USER_URL' | 'VITE_ADMIN_URL'): string | undefined {
  if (typeof import.meta === 'undefined') return undefined;
  return (import.meta as ImportMeta & { env?: Record<string, string> }).env?.[key];
}

function resolveSurfaceURL(
  path: string,
  envKey: 'VITE_PUBLIC_URL' | 'VITE_USER_URL' | 'VITE_ADMIN_URL',
  targetPort: string,
  sourcePorts: readonly string[],
): string {
  const normalized = path.startsWith('/') ? path : `/${path}`;
  if (typeof window === 'undefined') return normalized;
  const fromEnv = readPublicEnv(envKey);
  if (fromEnv) {
    return `${fromEnv.replace(/\/$/, '')}${normalized}`;
  }
  const { protocol, hostname, port } = window.location;
  if (sourcePorts.includes(port)) {
    return `${protocol}//${hostname}:${targetPort}${normalized}`;
  }
  return normalized;
}

/**
 * Validates an internal post-authentication redirect path (`?next=`).
 * Only same-origin `/app...` and `/admin...` paths are permitted so open
 * redirects and auth-loop targets (`/login`, `/setup`, `//evil`) are rejected.
 */
export function safeReturnPath(raw?: string | null): string | null {
  if (!raw) return null;
  const trimmed = raw.trim();
  if (!trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
    return null;
  }
  if (/[\u0000-\u001f\u007f]/.test(trimmed)) {
    return null;
  }
  try {
    const parsed = new URL(trimmed, 'https://geo.local');
    if (parsed.origin !== 'https://geo.local') return null;
    const p = parsed.pathname;
    const isApp = p === APP_ROUTES.home || p.startsWith(`${APP_ROUTES.home}/`);
    const isAdmin = p === ADMIN_ROUTES.home || p.startsWith(`${ADMIN_ROUTES.home}/`);
    if (!isApp && !isAdmin) return null;
    return `${p}${parsed.search}${parsed.hash}`;
  } catch {
    return null;
  }
}

export type PublicLoginURLOptions =
  | string
  | {
      next?: string | null;
      reason?: string | null;
    };

function buildPublicSurfacePath(basePath: string, next?: string | null, reason?: string | null): string {
  const q = new URLSearchParams();
  const safeNext = safeReturnPath(next);
  if (safeNext) q.set('next', safeNext);
  if (reason) q.set('reason', reason);
  const qs = q.toString();
  return qs ? `${basePath}?${qs}` : basePath;
}

/**
 * Absolute login URL for split Vite ports (5173 public / 5174 user / 5175 admin)
 * or same-origin nginx (`/login`), optionally carrying validated `?next=` and `?reason=`.
 */
export function resolvePublicLoginURL(opts?: PublicLoginURLOptions): string {
  const next = typeof opts === 'string' ? opts : opts?.next;
  const reason = typeof opts === 'string' ? undefined : opts?.reason;
  const path = buildPublicSurfacePath(PUBLIC_ROUTES.login, next, reason);
  return resolveSurfaceURL(path, 'VITE_PUBLIC_URL', '5173', ['5174', '5175']);
}

/** Absolute setup URL for split Vite ports or same-origin nginx. */
export function resolvePublicSetupURL(next?: string | null): string {
  const path = buildPublicSurfacePath(PUBLIC_ROUTES.setup, next);
  return resolveSurfaceURL(path, 'VITE_PUBLIC_URL', '5173', ['5174', '5175']);
}

/** Absolute recovery URL for split Vite ports or same-origin nginx. */
export function resolvePublicRecoveryURL(next?: string | null): string {
  const path = buildPublicSurfacePath(PUBLIC_ROUTES.recovery, next);
  return resolveSurfaceURL(path, 'VITE_PUBLIC_URL', '5173', ['5174', '5175']);
}

/**
 * Absolute user PWA home for split Vite ports (5174) or same-origin nginx (`/app`).
 */
export function resolveUserAppURL(path: string = APP_ROUTES.home): string {
  return resolveSurfaceURL(path, 'VITE_USER_URL', '5174', ['5173', '5175']);
}

/**
 * Absolute admin console URL for split Vite ports (5175) or same-origin nginx (`/admin/`).
 */
export function resolveAdminURL(path: string = ADMIN_ROUTES.home): string {
  const normalized = path.startsWith('/') ? path : `/${path}`;
  const url = resolveSurfaceURL(normalized, 'VITE_ADMIN_URL', '5175', ['5173', '5174']);
  if (
    url === ADMIN_ROUTES.home ||
    url.startsWith(`${ADMIN_ROUTES.home}?`) ||
    url.startsWith(`${ADMIN_ROUTES.home}#`)
  ) {
    return `${ADMIN_ROUTES.home}/${url.slice(ADMIN_ROUTES.home.length)}`;
  }
  return url;
}

/**
 * Resolves a post-auth destination from `?next=`, routing `/admin...` to the
 * admin surface and `/app...` (or invalid/absent targets) to the user PWA.
 */
export function resolvePostAuthDestination(
  next?: string | null,
  fallbackPath: string = APP_ROUTES.home,
): string {
  const safeNext = safeReturnPath(next);
  if (!safeNext) {
    return resolveUserAppURL(fallbackPath);
  }
  const { pathname } = new URL(safeNext, 'https://geo.local');
  if (pathname === ADMIN_ROUTES.home || pathname.startsWith(`${ADMIN_ROUTES.home}/`)) {
    return resolveAdminURL(safeNext);
  }
  return resolveUserAppURL(safeNext);
}
