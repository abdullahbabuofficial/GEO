-- 002_owners_auth.sql
-- Single-owner auth: owners, WebAuthn credentials, recovery codes, sessions.

CREATE TABLE IF NOT EXISTS owners (
  id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  display_name            TEXT NOT NULL,
  email                   TEXT,
  bootstrap_used          BOOLEAN NOT NULL DEFAULT FALSE,
  bootstrap_completed_at  TIMESTAMPTZ,
  theme_preference        TEXT NOT NULL DEFAULT 'system',
  settings                JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS owners_email_uidx
  ON owners (lower(email))
  WHERE email IS NOT NULL;

CREATE TABLE IF NOT EXISTS webauthn_credentials (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  credential_id   BYTEA NOT NULL,
  public_key      BYTEA NOT NULL,
  attestation_type TEXT,
  aaguid          BYTEA,
  sign_count      BIGINT NOT NULL DEFAULT 0,
  transports      TEXT[] NOT NULL DEFAULT '{}',
  backup_eligible BOOLEAN NOT NULL DEFAULT FALSE,
  backup_state    BOOLEAN NOT NULL DEFAULT FALSE,
  nickname        TEXT,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_used_at    TIMESTAMPTZ,
  CONSTRAINT webauthn_credentials_credential_id_uidx UNIQUE (credential_id)
);

CREATE INDEX IF NOT EXISTS webauthn_credentials_owner_idx
  ON webauthn_credentials (owner_id);

CREATE TABLE IF NOT EXISTS recovery_codes (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  code_hash       BYTEA NOT NULL,
  used_at         TIMESTAMPTZ,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS recovery_codes_owner_idx
  ON recovery_codes (owner_id);

CREATE TABLE IF NOT EXISTS sessions (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  token_hash      BYTEA NOT NULL,
  user_agent      TEXT,
  ip_hash         BYTEA,
  expires_at      TIMESTAMPTZ NOT NULL,
  revoked_at      TIMESTAMPTZ,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT sessions_token_hash_uidx UNIQUE (token_hash)
);

CREATE INDEX IF NOT EXISTS sessions_owner_idx ON sessions (owner_id);
CREATE INDEX IF NOT EXISTS sessions_expires_idx ON sessions (expires_at)
  WHERE revoked_at IS NULL;
