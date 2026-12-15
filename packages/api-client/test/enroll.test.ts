import assert from 'node:assert/strict';
import test from 'node:test';
import { enrollmentConfirmBody, mapEnrollmentStart } from '../src/enroll.ts';

const fixture = {
  device_id: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
  enrollment_token: 'enroll-token-fixture',
  expires_at: '2026-12-15T08:15:00.000Z',
  qr_payload: 'geo-enroll://enroll-token-fixture',
};

test('maps enroll-start fixture to the view model and confirm body uses enrollment_token', () => {
  const view = mapEnrollmentStart(fixture);
  assert.deepEqual(view, {
    deviceId: fixture.device_id,
    enrollmentToken: fixture.enrollment_token,
    expiresAt: fixture.expires_at,
    qrPayload: fixture.qr_payload,
  });

  const body = enrollmentConfirmBody(fixture, 'cHVibGljLWtleQ');
  assert.equal(body.enrollment_token, fixture.enrollment_token);
  assert.equal(body.device_public_key, 'cHVibGljLWtleQ');
  assert.deepEqual(Object.keys(body).sort(), ['device_public_key', 'enrollment_token']);
  assert.equal('enrollment_id' in body, false);
  assert.equal('enrollment_code' in body, false);
});
