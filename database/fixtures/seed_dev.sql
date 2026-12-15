-- seed_dev.sql — local / non-production fixtures only.
-- No real secrets, credentials, or production MSISDNs.
--
-- Run as a superuser / BYPASSRLS role (Compose POSTGRES_USER). With FORCE RLS,
-- non-bypass roles must SET LOCAL app.current_owner_id before DML.

SET app.current_owner_id = '00000000-0000-4000-8000-000000000001';

INSERT INTO owners (id, display_name, email, bootstrap_used, bootstrap_completed_at)
VALUES (
  '00000000-0000-4000-8000-000000000001',
  'Dev Owner',
  'dev-owner@example.local',
  TRUE,
  now()
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO devices (
  id, owner_id, name, platform, enrollment_state, public_key, public_key_alg, enrolled_at
) VALUES (
  '00000000-0000-4000-8000-000000000010',
  '00000000-0000-4000-8000-000000000001',
  'Dev Phone',
  'android',
  'enrolled',
  decode('010203040506', 'hex'),
  'Ed25519',
  now()
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO consents (owner_id, device_id, scope, granted, granted_at)
VALUES (
  '00000000-0000-4000-8000-000000000001',
  '00000000-0000-4000-8000-000000000010',
  'tracking',
  TRUE,
  now()
)
ON CONFLICT (owner_id, device_id, scope) DO NOTHING;

INSERT INTO consents (owner_id, device_id, scope, granted, granted_at)
VALUES (
  '00000000-0000-4000-8000-000000000001',
  NULL,
  'live_tracking',
  TRUE,
  now()
)
ON CONFLICT (owner_id, scope) WHERE device_id IS NULL DO NOTHING;

INSERT INTO geofences (id, owner_id, name, shape, center, radius_m, active)
VALUES (
  '00000000-0000-4000-8000-000000000020',
  '00000000-0000-4000-8000-000000000001',
  'Home (dev)',
  'circle',
  ST_GeogFromText('SRID=4326;POINT(-0.1276 51.5072)'),
  250,
  TRUE
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO camara_subscriptions (
  id, owner_id, device_id, provider, external_id, event_type, status, simulated
) VALUES (
  '00000000-0000-4000-8000-000000000030',
  '00000000-0000-4000-8000-000000000001',
  '00000000-0000-4000-8000-000000000010',
  'simulator',
  'sub-dev-001',
  'location-verification',
  'active',
  TRUE
)
ON CONFLICT (id) DO NOTHING;
