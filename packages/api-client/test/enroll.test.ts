import assert from 'node:assert/strict';
import { describe, test } from 'node:test';
import {
  enrollmentConfirmBody,
  mapEnrollmentStart,
  type DeviceEnrollStartResponse,
} from '../src/index.ts';

const VALID_START_FIXTURE: DeviceEnrollStartResponse = {
  device_id: 'dev-sample-0001',
  enrollment_token: 'sample-enrollment-token',
  expires_at: '2026-12-15T09:15:00Z',
  qr_payload: 'geo-enroll://sample-enrollment-token',
};

describe('UXP-03 enrollment token mapping', () => {
  test('mapEnrollmentStart maps valid server payload to EnrollmentView', () => {
    const view = mapEnrollmentStart(VALID_START_FIXTURE);
    assert.deepEqual(view, {
      deviceId: 'dev-sample-0001',
      enrollmentToken: 'sample-enrollment-token',
      expiresAt: '2026-12-15T09:15:00Z',
      qrPayload: 'geo-enroll://sample-enrollment-token',
    });
  });

  for (const requiredField of [
    'device_id',
    'enrollment_token',
    'expires_at',
    'qr_payload',
  ] as const) {
    test(`mapEnrollmentStart throws when ${requiredField} is missing`, () => {
      const broken = { ...VALID_START_FIXTURE } as Record<string, unknown>;
      delete broken[requiredField];
      assert.throws(
        () => mapEnrollmentStart(broken as unknown as DeviceEnrollStartResponse),
        new RegExp(requiredField),
      );
    });

    test(`mapEnrollmentStart throws when ${requiredField} is blank`, () => {
      const broken = { ...VALID_START_FIXTURE, [requiredField]: '   ' };
      assert.throws(
        () => mapEnrollmentStart(broken),
        new RegExp(requiredField),
      );
    });
  }

  test('mapEnrollmentStart rejects legacy enrollment_id/enrollment_code shape without enrollment_token', () => {
    const legacyShape = {
      enrollment_id: 'old-id',
      enrollment_code: 'old-code',
      expires_at: '2026-12-15T09:15:00Z',
    };
    assert.throws(
      () => mapEnrollmentStart(legacyShape as unknown as DeviceEnrollStartResponse),
      /device_id.*enrollment_token.*qr_payload/,
    );
  });

  test('mapEnrollmentStart throws on non-object input', () => {
    assert.throws(
      () => mapEnrollmentStart(null as unknown as DeviceEnrollStartResponse),
      /expected an object/i,
    );
  });

  test('enrollmentConfirmBody uses enrollment_token and never invents a device_public_key', () => {
    const body = enrollmentConfirmBody(VALID_START_FIXTURE);
    assert.deepEqual(body, {
      enrollment_token: 'sample-enrollment-token',
    });
    assert.equal('device_public_key' in body, false);
    assert.equal('enrollment_id' in body, false);
    assert.equal('enrollment_code' in body, false);
  });

  test('enrollmentConfirmBody omits device_public_key when blank or whitespace', () => {
    const body = enrollmentConfirmBody({ enrollment_token: 'tok-blank-key' }, '   ');
    assert.deepEqual(body, { enrollment_token: 'tok-blank-key' });
    assert.equal('device_public_key' in body, false);
  });

  test('enrollmentConfirmBody includes explicit devicePublicKey and extras when supplied', () => {
    const body = enrollmentConfirmBody(
      { enrollment_token: 'tok-with-key' },
      '  dGVzdC1wdWJsaWMta2V5  ',
      { device_label: 'Field Phone', platform: 'android' },
    );
    assert.deepEqual(body, {
      enrollment_token: 'tok-with-key',
      device_public_key: 'dGVzdC1wdWJsaWMta2V5',
      device_label: 'Field Phone',
      platform: 'android',
    });
  });

  test('enrollmentConfirmBody throws when enrollment_token is missing or empty', () => {
    assert.throws(
      () => enrollmentConfirmBody({ enrollment_token: '' }),
      /enrollment_token/,
    );
    assert.throws(
      () => enrollmentConfirmBody(null as unknown as { enrollment_token: string }),
      /enrollment_token/,
    );
  });
});
