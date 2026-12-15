-- 003_devices.sql
-- Enrolled tracking devices and public keys for ingest auth.

CREATE TYPE device_enrollment_state AS ENUM (
  'pending',
  'enrolled',
  'revoked',
  'expired'
);

CREATE TABLE IF NOT EXISTS devices (
  id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id          UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  name              TEXT NOT NULL,
  platform          TEXT NOT NULL DEFAULT 'unknown',
  enrollment_state  device_enrollment_state NOT NULL DEFAULT 'pending',
  enrollment_token_hash BYTEA,
  public_key        BYTEA,
  public_key_alg    TEXT,
  msisdn_enc        BYTEA,
  last_seen_at      TIMESTAMPTZ,
  enrolled_at       TIMESTAMPTZ,
  revoked_at        TIMESTAMPTZ,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS devices_owner_idx ON devices (owner_id);
CREATE INDEX IF NOT EXISTS devices_enrollment_state_idx
  ON devices (owner_id, enrollment_state);
CREATE UNIQUE INDEX IF NOT EXISTS devices_enrollment_token_hash_uidx
  ON devices (enrollment_token_hash)
  WHERE enrollment_token_hash IS NOT NULL;
