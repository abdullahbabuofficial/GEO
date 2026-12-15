/**
 * Device enrollment shapes returned by core-api (`internal/auth/devices.go`).
 * Start: device_id, enrollment_token, expires_at, qr_payload.
 * Confirm: enrollment_token plus device_public_key.
 */

export interface DeviceEnrollStartResponse {
  device_id: string;
  enrollment_token: string;
  expires_at: string;
  qr_payload: string;
}

export interface DeviceEnrollConfirmRequest {
  enrollment_token: string;
  device_public_key: string;
  device_label?: string;
  platform?: 'android' | 'ios' | 'web' | 'simulator';
}

/** Fields the enroll screen renders from an enroll-start response. */
export interface EnrollmentView {
  deviceId: string;
  enrollmentToken: string;
  expiresAt: string;
  qrPayload: string;
}

const START_FIELDS = ['device_id', 'enrollment_token', 'expires_at', 'qr_payload'] as const;

export function mapEnrollmentStart(body: DeviceEnrollStartResponse): EnrollmentView {
  const missing = START_FIELDS.filter((key) => !body?.[key]);
  if (missing.length > 0) {
    throw new Error(`Enrollment start response is missing ${missing.join(', ')}`);
  }
  return {
    deviceId: body.device_id,
    enrollmentToken: body.enrollment_token,
    expiresAt: body.expires_at,
    qrPayload: body.qr_payload,
  };
}

/**
 * Confirm body for the device being enrolled.
 * Callers pass the phone's public key. This helper does not generate one.
 */
export function enrollmentConfirmBody(
  enrollment: { enrollment_token: string },
  devicePublicKey: string,
  extras?: { device_label?: string; platform?: DeviceEnrollConfirmRequest['platform'] },
): DeviceEnrollConfirmRequest {
  const body: DeviceEnrollConfirmRequest = {
    enrollment_token: enrollment.enrollment_token,
    device_public_key: devicePublicKey,
  };
  if (extras?.device_label) body.device_label = extras.device_label;
  if (extras?.platform) body.platform = extras.platform;
  return body;
}
