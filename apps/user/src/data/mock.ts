export const mockDevices = [
  {
    id: 'dev_alpha',
    name: 'Field Unit Alpha',
    status: 'online' as const,
    lastSeen: '12s ago',
    accuracyM: 18,
    confidence: 0.91,
  },
  {
    id: 'dev_bravo',
    name: 'Courier Bravo',
    status: 'idle' as const,
    lastSeen: '2m ago',
    accuracyM: 42,
    confidence: 0.74,
  },
  {
    id: 'dev_charlie',
    name: 'Site Charlie',
    status: 'offline' as const,
    lastSeen: '1h ago',
    accuracyM: null,
    confidence: 0.2,
  },
];

export const mockPlaces = [
  { id: 'plc_hq', name: 'HQ Perimeter', type: 'geofence', radiusM: 250, devicesInside: 1 },
  { id: 'plc_yard', name: 'North Yard', type: 'geofence', radiusM: 120, devicesInside: 0 },
  { id: 'plc_dock', name: 'Dock Zone', type: 'place', radiusM: 80, devicesInside: 1 },
];

export const mockAlerts = [
  { id: 'al_1', title: 'Exit: HQ Perimeter', device: 'Field Unit Alpha', severity: 'warning', at: '09:14' },
  { id: 'al_2', title: 'Low confidence fix', device: 'Courier Bravo', severity: 'critical', at: '08:51' },
];

export const mockTrips = [
  { id: 'tr_1', device: 'Field Unit Alpha', distanceKm: 12.4, durationMin: 38, status: 'recorded' },
  { id: 'tr_2', device: 'Courier Bravo', distanceKm: 4.1, durationMin: 17, status: 'recording' },
];

export const mockLivePoint = {
  lon: -0.1276,
  lat: 51.5072,
  accuracyM: 22,
};
