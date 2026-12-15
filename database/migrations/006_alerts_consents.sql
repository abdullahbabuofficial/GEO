-- 006_alerts_consents.sql
-- Alerts and per-device tracking consents.

CREATE TYPE alert_kind AS ENUM (
  'geofence_enter',
  'geofence_exit',
  'device_offline',
  'tamper_suspected',
  'consent_revoked',
  'system'
);

CREATE TYPE alert_severity AS ENUM ('info', 'warning', 'critical');

CREATE TABLE IF NOT EXISTS alerts (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  device_id       UUID REFERENCES devices(id) ON DELETE SET NULL,
  geofence_id     UUID REFERENCES geofences(id) ON DELETE SET NULL,
  kind            alert_kind NOT NULL,
  severity        alert_severity NOT NULL DEFAULT 'info',
  title           TEXT NOT NULL,
  body            TEXT,
  payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
  acknowledged_at TIMESTAMPTZ,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS alerts_owner_created_idx
  ON alerts (owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS alerts_unacked_idx
  ON alerts (owner_id)
  WHERE acknowledged_at IS NULL;

CREATE TABLE IF NOT EXISTS consents (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  scope           TEXT NOT NULL DEFAULT 'tracking',
  granted         BOOLEAN NOT NULL DEFAULT FALSE,
  granted_at      TIMESTAMPTZ,
  revoked_at      TIMESTAMPTZ,
  note            TEXT,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT consents_owner_device_scope_uidx UNIQUE (owner_id, device_id, scope)
);

CREATE INDEX IF NOT EXISTS consents_device_idx ON consents (device_id);
