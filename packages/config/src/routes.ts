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

/**
 * Absolute login URL for split Vite ports (5173 public / 5174 user / 5175 admin)
 * or same-origin nginx (`/login`).
 */
export function resolvePublicLoginURL(): string {
  if (typeof window === 'undefined') return PUBLIC_ROUTES.login;
  const fromEnv =
    typeof import.meta !== 'undefined'
      ? (import.meta as ImportMeta & { env?: Record<string, string> }).env?.VITE_PUBLIC_URL
      : undefined;
  if (fromEnv) {
    return `${fromEnv.replace(/\/$/, '')}${PUBLIC_ROUTES.login}`;
  }
  const { protocol, hostname, port } = window.location;
  if (port === '5174' || port === '5175') {
    return `${protocol}//${hostname}:5173${PUBLIC_ROUTES.login}`;
  }
  return PUBLIC_ROUTES.login;
}

/** Absolute setup URL for split Vite ports or same-origin nginx. */
export function resolvePublicSetupURL(): string {
  if (typeof window === 'undefined') return PUBLIC_ROUTES.setup;
  const fromEnv =
    typeof import.meta !== 'undefined'
      ? (import.meta as ImportMeta & { env?: Record<string, string> }).env?.VITE_PUBLIC_URL
      : undefined;
  if (fromEnv) {
    return `${fromEnv.replace(/\/$/, '')}${PUBLIC_ROUTES.setup}`;
  }
  const { protocol, hostname, port } = window.location;
  if (port === '5174' || port === '5175') {
    return `${protocol}//${hostname}:5173${PUBLIC_ROUTES.setup}`;
  }
  return PUBLIC_ROUTES.setup;
}

/**
 * Absolute user PWA home for split Vite ports (5174) or same-origin nginx (`/app`).
 */
export function resolveUserAppURL(path: string = APP_ROUTES.home): string {
  const normalized = path.startsWith('/') ? path : `/${path}`;
  if (typeof window === 'undefined') return normalized;
  const fromEnv =
    typeof import.meta !== 'undefined'
      ? (import.meta as ImportMeta & { env?: Record<string, string> }).env?.VITE_USER_URL
      : undefined;
  if (fromEnv) {
    return `${fromEnv.replace(/\/$/, '')}${normalized}`;
  }
  const { protocol, hostname, port } = window.location;
  if (port === '5173' || port === '5175') {
    return `${protocol}//${hostname}:5174${normalized}`;
  }
  return normalized;
}
