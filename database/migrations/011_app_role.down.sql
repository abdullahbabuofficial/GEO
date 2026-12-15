-- migrate:no-transaction
-- Reverse 011_app_role.sql. Does not disable FORCE ROW LEVEL SECURITY.

DROP FUNCTION IF EXISTS auth_take_ceremony(uuid);
DROP FUNCTION IF EXISTS auth_device_by_enrollment_hash(bytea);
DROP FUNCTION IF EXISTS auth_device_by_id(uuid);
DROP FUNCTION IF EXISTS auth_credential_by_id(bytea);
DROP FUNCTION IF EXISTS auth_session_by_id(uuid);
DROP FUNCTION IF EXISTS auth_session_by_token_hash(bytea);
DROP FUNCTION IF EXISTS auth_primary_owner();
DROP FUNCTION IF EXISTS auth_setup_completed_at();
DROP FUNCTION IF EXISTS auth_owner_exists();

DROP TABLE IF EXISTS webauthn_ceremonies;

ALTER TABLE sessions DROP COLUMN IF EXISTS step_up_expires_at;
ALTER TABLE sessions DROP COLUMN IF EXISTS refresh_token_hash;
ALTER TABLE sessions DROP COLUMN IF EXISTS user_agent_hash;
ALTER TABLE webauthn_credentials DROP COLUMN IF EXISTS revoked_at;
ALTER TABLE devices DROP COLUMN IF EXISTS device_token_hash;
ALTER TABLE devices DROP COLUMN IF EXISTS enrollment_token_expires_at;
ALTER TABLE recovery_codes DROP COLUMN IF EXISTS expires_at;

GRANT EXECUTE ON FUNCTION public.retention_purge_trip_points(integer) TO PUBLIC;
GRANT EXECUTE ON FUNCTION public.retention_purge_audit_events(integer) TO PUBLIC;
GRANT EXECUTE ON FUNCTION public.retention_purge_camara_dedup(integer) TO PUBLIC;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
  REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM geo_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  REVOKE USAGE, SELECT ON SEQUENCES FROM geo_app;

REVOKE ALL ON ALL TABLES IN SCHEMA public FROM geo_app;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM geo_app;
REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM geo_app;
REVOKE USAGE ON SCHEMA public FROM geo_app;

DO $$
BEGIN
  EXECUTE format('REVOKE ALL PRIVILEGES ON DATABASE %I FROM geo_app', current_database());
END
$$;

DROP OWNED BY geo_app;
DROP ROLE IF EXISTS geo_app;
