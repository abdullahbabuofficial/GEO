/**
 * Device enrollment wire contracts & pure mappers (UXP-03).
 * Source of truth: internal/auth/devices.go (EnrollStartResult / EnrollConfirmRequest).
 */

export interface DeviceEnrollStartResponse {
  device_id: string;
  enrollment_token: string;
  expires_at: string;
  qr_payload: string;
}

export interface DeviceEnrollConfirmRequest {
  enrollment_token: string;
  device_public_key?: string;
  device_label?: string;
  platform?: 'android' | 'ios' | 'web' | 'simulator';
}

export interface EnrollmentView {
  deviceId: string;
  enrollmentToken: string;
  expiresAt: string;
  qrPayload: string;
}

const REQUIRED_START_FIELDS = [
  'device_id',
  'enrollment_token',
  'expires_at',
  'qr_payload',
] as const;

function isNonEmptyString(value: unknown): value is string {
  return typeof value === 'string' && value.trim().length > 0;
}

/**
 * Validate and map a `POST /api/v1/devices/enroll/start` response into the UI view model.
 * Throws a descriptive error if any of the four required wire fields is missing or empty.
 */
export function mapEnrollmentStart(body: DeviceEnrollStartResponse): EnrollmentView {
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    throw new Error('Invalid enrollment start response: expected an object');
  }

  const record = body as unknown as Record<string, unknown>;
  const missing = REQUIRED_START_FIELDS.filter((field) => !isNonEmptyString(record[field]));
  if (missing.length > 0) {
    throw new Error(
      `Invalid enrollment start response: missing required field(s): ${missing.join(', ')}`,
    );
  }

  return {
    deviceId: body.device_id,
    enrollmentToken: body.enrollment_token,
    expiresAt: body.expires_at,
    qrPayload: body.qr_payload,
  };
}

/**
 * Build a `POST /api/v1/devices/enroll/confirm` request body from an enrollment token.
 * Never fabricates or generates a placeholder `device_public_key`.
 */
export function enrollmentConfirmBody(
  enrollment: { enrollment_token: string },
  devicePublicKey?: string,
  extras?: {
    device_label?: string;
    platform?: DeviceEnrollConfirmRequest['platform'];
  },
): DeviceEnrollConfirmRequest {
  if (!enrollment || typeof enrollment !== 'object' || !isNonEmptyString(enrollment.enrollment_token)) {
    throw new Error('Invalid enrollment confirm input: missing required field enrollment_token');
  }

  const payload: DeviceEnrollConfirmRequest = {
    enrollment_token: enrollment.enrollment_token,
  };

  if (isNonEmptyString(devicePublicKey)) {
    payload.device_public_key = devicePublicKey.trim();
  }

  if (isNonEmptyString(extras?.device_label)) {
    payload.device_label = extras.device_label.trim();
  }

  if (extras?.platform) {
    payload.platform = extras.platform;
  }

  return payload;
}
