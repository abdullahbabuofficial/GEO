/**
 * Demo fixtures retained for StateSwitcher / design QA only.
 * Live pages use @geo/api-client + TanStack Query.
 * Delete once design-state overrides no longer need sample shapes.
 */
export const mockDevices = [
  {
    id: 'dev_alpha',
    name: 'Field Unit Alpha',
    status: 'online' as const,
    lastSeen: '12s ago',
    accuracyM: 18,
    confidence: 0.91,
  },
];

export const mockLivePoint = {
  lon: -0.1276,
  lat: 51.5072,
  accuracyM: 22,
};
