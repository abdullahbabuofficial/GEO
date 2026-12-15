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
  deviceDetail: '/app/devices/:deviceId',
  places: '/app/places',
  placeDetail: '/app/places/:placeId',
  alerts: '/app/alerts',
  trips: '/app/trips',
  more: '/app/more',
  settings: '/app/settings',
  privacy: '/app/privacy',
  offline: '/app/offline',
} as const;

export const ADMIN_ROUTES = {
  home: '/admin',
  stepUp: '/admin/step-up',
  audit: '/admin/audit',
  devices: '/admin/devices',
  sessions: '/admin/sessions',
  system: '/admin/system',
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
  { id: 'audit', label: 'Audit', path: ADMIN_ROUTES.audit },
  { id: 'devices', label: 'Devices', path: ADMIN_ROUTES.devices },
  { id: 'sessions', label: 'Sessions', path: ADMIN_ROUTES.sessions },
  { id: 'system', label: 'System', path: ADMIN_ROUTES.system },
] as const;

export function deviceDetailPath(deviceId: string): string {
  return `/app/devices/${encodeURIComponent(deviceId)}`;
}

export function placeDetailPath(placeId: string): string {
  return `/app/places/${encodeURIComponent(placeId)}`;
}
