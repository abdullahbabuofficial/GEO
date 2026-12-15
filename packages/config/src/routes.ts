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

export const ADMIN_NAV = [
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

export function deviceDetailPath(deviceId: string): string {
  return `/app/devices/${encodeURIComponent(deviceId)}`;
}

export function placeDetailPath(placeId: string): string {
  return `/app/places/${encodeURIComponent(placeId)}`;
}

export function tripDetailPath(tripId: string): string {
  return `/app/trips/${encodeURIComponent(tripId)}`;
}
