import assert from 'node:assert/strict';
import test from 'node:test';

import { isSimulatedLivePoint } from './index.ts';

test('simulated live points are labeled', () => {
  assert.equal(isSimulatedLivePoint({ simulated: true }), true);
  assert.equal(isSimulatedLivePoint({ data_label: 'simulated' }), true);
  assert.equal(isSimulatedLivePoint({ mocked: true }), true);
  assert.equal(
    isSimulatedLivePoint({
      device_id: 'd',
      recorded_at: '',
      received_at: '',
      latitude: 1,
      longitude: 2,
      stale: false,
      expires_at: '',
    }),
    false,
  );
  assert.equal(isSimulatedLivePoint(undefined), false);
});
