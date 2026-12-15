import assert from 'node:assert/strict';
import test from 'node:test';
import { createApiClient } from '../src/index.ts';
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

test('enrollConfirm sends X-CSRF-Token from the same csrf hook as other JSON mutations', async () => {
  const calls: { url: string; csrf: string | null; body: string }[] = [];
  const client = createApiClient({
    getCsrfToken: () => 'csrf-fixture',
    fetch: async (input, init) => {
      const headers = new Headers(init?.headers);
      calls.push({
        url: String(input),
        csrf: headers.get('X-CSRF-Token'),
        body: String(init?.body ?? ''),
      });
      return new Response(
        JSON.stringify({
          id: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
          owner_id: 'owner',
          label: 'Simulator',
          platform: 'simulator',
          status: 'active',
          created_at: '2026-12-15T08:15:00.000Z',
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      );
    },
  });

  await client.devices.enrollConfirm(enrollmentConfirmBody(fixture, 'cHVibGljLWtleQ'));

  assert.equal(calls.length, 1);
  assert.equal(calls[0]?.url, '/api/v1/devices/enroll/confirm');
  assert.equal(calls[0]?.csrf, 'csrf-fixture');
  const posted = JSON.parse(calls[0]?.body ?? '{}') as { enrollment_token?: string };
  assert.equal(posted.enrollment_token, fixture.enrollment_token);
});
