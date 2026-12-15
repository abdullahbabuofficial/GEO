-- migrate:no-transaction
-- 011_app_role.sql
-- Runtime role for core-api. Not a superuser and not BYPASSRLS, so FORCE ROW
-- LEVEL SECURITY applies. Migrations keep using the owner role (Compose
-- POSTGRES_USER, a superuser). The dev password matches POSTGRES_APP_PASSWORD.
-- Production should ALTER ROLE geo_app PASSWORD from a secret after migrate;
-- do not point DATABASE_URL at the migration superuser.
--
-- CREATE ROLE cannot run inside a transaction. This file is applied with
-- autocommit. Leading marker: migrate:no-transaction.

CREATE ROLE geo_app WITH
  LOGIN
  NOSUPERUSER
  NOCREATEDB
  NOCREATEROLE
  NOINHERIT
  NOBYPASSRLS
  PASSWORD 'geo_app_dev_change_me';

ALTER ROLE geo_app WITH
  LOGIN
  NOSUPERUSER
  NOCREATEDB
  NOCREATEROLE
  NOINHERIT
  NOBYPASSRLS
  PASSWORD 'geo_app_dev_change_me';

COMMENT ON ROLE geo_app IS
  'GEO Sentinel runtime. rolsuper=false, rolbypassrls=false. Set app.current_owner_id per transaction.';

-- Columns the Go Store already writes. Nullable so existing rows stay valid.
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS step_up_expires_at TIMESTAMPTZ;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS refresh_token_hash BYTEA;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS user_agent_hash BYTEA;

ALTER TABLE webauthn_credentials ADD COLUMN IF NOT EXISTS revoked_at TIMESTAMPTZ;

ALTER TABLE devices ADD COLUMN IF NOT EXISTS device_token_hash BYTEA;
ALTER TABLE devices ADD COLUMN IF NOT EXISTS enrollment_token_expires_at TIMESTAMPTZ;

ALTER TABLE recovery_codes ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

-- Short-lived WebAuthn challenges. Not location data.
CREATE TABLE IF NOT EXISTS webauthn_ceremonies (
  id          UUID PRIMARY KEY,
  kind        TEXT NOT NULL,
  owner_id    UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  challenge   BYTEA NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL,
  step_up     BOOLEAN NOT NULL DEFAULT FALSE,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Keep FORCE ROW LEVEL SECURITY on the tables the migration owner created.
-- Superusers still bypass RLS (PostgreSQL). geo_app does not.
DO $$
DECLARE
  t TEXT;
BEGIN
  FOREACH t IN ARRAY ARRAY[
    'owners',
    'webauthn_credentials',
    'recovery_codes',
    'sessions',
    'devices',
    'geofences',
    'trips',
    'trip_points',
    'alerts',
    'consents',
    'audit_events',
    'camara_subscriptions',
    'camara_events_dedup',
    'webauthn_ceremonies'
  ]
  LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
  END LOOP;
END
$$;

DROP POLICY IF EXISTS webauthn_ceremonies_isolation ON webauthn_ceremonies;
CREATE POLICY webauthn_ceremonies_isolation ON webauthn_ceremonies
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

-- Lookups that must run before the caller knows the owner (session cookie,
-- single-owner setup, enrollment token). SECURITY DEFINER runs as the
-- migration owner. Direct SELECT by geo_app still sees zero rows when the
-- GUC is unset. Each function returns at most the row the argument names.

CREATE OR REPLACE FUNCTION auth_owner_exists()
RETURNS BOOLEAN
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT EXISTS (SELECT 1 FROM public.owners);
$$;

CREATE OR REPLACE FUNCTION auth_setup_completed_at()
RETURNS TIMESTAMPTZ
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT bootstrap_completed_at
  FROM public.owners
  WHERE bootstrap_completed_at IS NOT NULL
  ORDER BY bootstrap_completed_at
  LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION auth_primary_owner()
RETURNS SETOF public.owners
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT *
  FROM public.owners
  ORDER BY (bootstrap_completed_at IS NULL), created_at
  LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION auth_session_by_token_hash(p_hash BYTEA)
RETURNS SETOF public.sessions
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT * FROM public.sessions WHERE token_hash = p_hash;
$$;

CREATE OR REPLACE FUNCTION auth_session_by_id(p_id UUID)
RETURNS SETOF public.sessions
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT * FROM public.sessions WHERE id = p_id;
$$;

CREATE OR REPLACE FUNCTION auth_credential_by_id(p_credential_id BYTEA)
RETURNS SETOF public.webauthn_credentials
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT * FROM public.webauthn_credentials WHERE credential_id = p_credential_id;
$$;

CREATE OR REPLACE FUNCTION auth_device_by_id(p_id UUID)
RETURNS SETOF public.devices
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT * FROM public.devices WHERE id = p_id;
$$;

CREATE OR REPLACE FUNCTION auth_device_by_enrollment_hash(p_hash BYTEA)
RETURNS SETOF public.devices
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  SELECT * FROM public.devices WHERE enrollment_token_hash = p_hash;
$$;

CREATE OR REPLACE FUNCTION auth_take_ceremony(p_id UUID)
RETURNS SETOF public.webauthn_ceremonies
LANGUAGE sql
SECURITY DEFINER
SET search_path = pg_catalog, public
SET row_security = off
AS $$
  DELETE FROM public.webauthn_ceremonies WHERE id = p_id RETURNING *;
$$;

DO $$
BEGIN
  EXECUTE format('GRANT CONNECT ON DATABASE %I TO geo_app', current_database());
END
$$;

GRANT USAGE ON SCHEMA public TO geo_app;

GRANT SELECT, INSERT, UPDATE, DELETE ON
  owners,
  webauthn_credentials,
  recovery_codes,
  sessions,
  devices,
  geofences,
  trips,
  trip_points,
  alerts,
  consents,
  audit_events,
  camara_subscriptions,
  camara_events_dedup,
  webauthn_ceremonies
TO geo_app;

GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO geo_app;

DO $$
DECLARE
  r RECORD;
BEGIN
  FOR r IN
    SELECT t.typname
    FROM pg_type t
    JOIN pg_namespace n ON n.oid = t.typnamespace
    WHERE n.nspname = 'public' AND t.typtype = 'e'
  LOOP
    EXECUTE format('GRANT USAGE ON TYPE public.%I TO geo_app', r.typname);
  END LOOP;
END
$$;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO geo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT USAGE, SELECT ON SEQUENCES TO geo_app;

REVOKE ALL ON FUNCTION auth_owner_exists() FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_setup_completed_at() FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_primary_owner() FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_session_by_token_hash(bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_session_by_id(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_credential_by_id(bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_device_by_id(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_device_by_enrollment_hash(bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION auth_take_ceremony(uuid) FROM PUBLIC;

GRANT EXECUTE ON FUNCTION auth_owner_exists() TO geo_app;
GRANT EXECUTE ON FUNCTION auth_setup_completed_at() TO geo_app;
GRANT EXECUTE ON FUNCTION auth_primary_owner() TO geo_app;
GRANT EXECUTE ON FUNCTION auth_session_by_token_hash(bytea) TO geo_app;
GRANT EXECUTE ON FUNCTION auth_session_by_id(uuid) TO geo_app;
GRANT EXECUTE ON FUNCTION auth_credential_by_id(bytea) TO geo_app;
GRANT EXECUTE ON FUNCTION auth_device_by_id(uuid) TO geo_app;
GRANT EXECUTE ON FUNCTION auth_device_by_enrollment_hash(bytea) TO geo_app;
GRANT EXECUTE ON FUNCTION auth_take_ceremony(uuid) TO geo_app;

-- Least privilege: retention purge is SECURITY DEFINER and turns row_security
-- off. PUBLIC (and therefore geo_app) must not be able to call it.
REVOKE ALL ON FUNCTION public.retention_purge_trip_points(integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.retention_purge_audit_events(integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.retention_purge_camara_dedup(integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION public.retention_purge_trip_points(integer) FROM geo_app;
REVOKE ALL ON FUNCTION public.retention_purge_audit_events(integer) FROM geo_app;
REVOKE ALL ON FUNCTION public.retention_purge_camara_dedup(integer) FROM geo_app;
