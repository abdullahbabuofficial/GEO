-- 011_remediation_schema.sql
-- Idempotent schema alignment for auth ceremonies/sessions, device tokens,
-- owner-level consents, trip point idempotency/altitude, and CAMARA evidence.

-- 1. sessions: step-up window, refresh token hash, and user-agent hash.
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS step_up_expires_at TIMESTAMPTZ;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS refresh_token_hash BYTEA;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS user_agent_hash BYTEA;

CREATE UNIQUE INDEX IF NOT EXISTS sessions_refresh_token_hash_uidx
  ON sessions (refresh_token_hash)
  WHERE refresh_token_hash IS NOT NULL;

-- 2. webauthn_credentials: soft revocation timestamp.
ALTER TABLE webauthn_credentials ADD COLUMN IF NOT EXISTS revoked_at TIMESTAMPTZ;

-- 3. recovery_codes: optional expiry timestamp.
ALTER TABLE recovery_codes ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

-- 4. webauthn_ceremonies: short-lived single-use registration/login/step-up state.
CREATE TABLE IF NOT EXISTS webauthn_ceremonies (
  id           TEXT PRIMARY KEY,
  kind         TEXT NOT NULL,
  owner_id     UUID REFERENCES owners(id) ON DELETE CASCADE,
  challenge    BYTEA NOT NULL,
  step_up      BOOLEAN NOT NULL DEFAULT FALSE,
  session_data JSONB NOT NULL DEFAULT '{}'::jsonb,
  expires_at   TIMESTAMPTZ NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS webauthn_ceremonies_expires_idx
  ON webauthn_ceremonies (expires_at);

-- 5. devices: device auth token hash, enrollment expiry, and ingest signing secret.
ALTER TABLE devices ADD COLUMN IF NOT EXISTS device_token_hash BYTEA;
ALTER TABLE devices ADD COLUMN IF NOT EXISTS enrollment_token_expires_at TIMESTAMPTZ;
ALTER TABLE devices ADD COLUMN IF NOT EXISTS ingest_secret BYTEA;

CREATE UNIQUE INDEX IF NOT EXISTS devices_device_token_hash_uidx
  ON devices (device_token_hash)
  WHERE device_token_hash IS NOT NULL;

-- 6. consents: allow owner-level purposes (device_id IS NULL) alongside per-device consents.
ALTER TABLE consents ALTER COLUMN device_id DROP NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS consents_owner_scope_null_device_uidx
  ON consents (owner_id, scope)
  WHERE device_id IS NULL;

-- 7. trip_points: monotonic sequence, idempotency key, and altitude.
ALTER TABLE trip_points ADD COLUMN IF NOT EXISTS seq BIGINT;
ALTER TABLE trip_points ADD COLUMN IF NOT EXISTS idempotency_key TEXT;
ALTER TABLE trip_points ADD COLUMN IF NOT EXISTS altitude_m DOUBLE PRECISION;

DO $$
BEGIN
  CREATE UNIQUE INDEX IF NOT EXISTS trip_points_trip_seq_uidx
    ON trip_points (trip_id, seq)
    WHERE seq IS NOT NULL;
EXCEPTION
  WHEN feature_not_supported THEN
    -- TimescaleDB hypertables require the partitioning column in unique indexes.
    CREATE UNIQUE INDEX IF NOT EXISTS trip_points_trip_seq_uidx
      ON trip_points (trip_id, seq, recorded_at)
      WHERE seq IS NOT NULL;
END
$$;

DO $$
BEGIN
  CREATE UNIQUE INDEX IF NOT EXISTS trip_points_trip_idem_uidx
    ON trip_points (trip_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
EXCEPTION
  WHEN feature_not_supported THEN
    CREATE UNIQUE INDEX IF NOT EXISTS trip_points_trip_idem_uidx
      ON trip_points (trip_id, idempotency_key, recorded_at)
      WHERE idempotency_key IS NOT NULL;
END
$$;

-- 8. camara_evidence: verified carrier verification & SIM-swap evidence (simulated or provider).
CREATE TABLE IF NOT EXISTS camara_evidence (
  id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id    UUID REFERENCES owners(id) ON DELETE CASCADE,
  device_id   TEXT NOT NULL,
  event_id    TEXT NOT NULL,
  provider    TEXT NOT NULL DEFAULT 'simulator',
  event_type  TEXT NOT NULL,
  simulated   BOOLEAN NOT NULL DEFAULT TRUE,
  accepted    BOOLEAN NOT NULL DEFAULT TRUE,
  reason      TEXT,
  payload     JSONB NOT NULL DEFAULT '{}'::jsonb,
  observed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT camara_evidence_provider_event_uidx UNIQUE (provider, event_id)
);

CREATE INDEX IF NOT EXISTS camara_evidence_owner_observed_idx
  ON camara_evidence (owner_id, observed_at DESC);
