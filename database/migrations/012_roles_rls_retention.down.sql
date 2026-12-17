-- migrate:no-transaction
-- Reverse 012_roles_rls_retention.sql.
-- Restores the 009 dedup policy and the 010 retention functions.
-- Does not drop owner, device, or geofence rows.

DROP POLICY IF EXISTS camara_events_dedup_isolation ON camara_events_dedup;
CREATE POLICY camara_events_dedup_isolation ON camara_events_dedup
  USING (owner_id IS NULL OR owner_id = current_owner_id())
  WITH CHECK (owner_id IS NULL OR owner_id = current_owner_id());

DROP POLICY IF EXISTS webauthn_ceremonies_isolation ON webauthn_ceremonies;
ALTER TABLE webauthn_ceremonies NO FORCE ROW LEVEL SECURITY;
ALTER TABLE webauthn_ceremonies DISABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS camara_evidence_isolation ON camara_evidence;
ALTER TABLE camara_evidence NO FORCE ROW LEVEL SECURITY;
ALTER TABLE camara_evidence DISABLE ROW LEVEL SECURITY;

CREATE OR REPLACE FUNCTION audit_events_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'audit_events is append-only';
END
$$;

CREATE OR REPLACE FUNCTION retention_purge_trip_points(retention_days INTEGER DEFAULT 7)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
  deleted_count BIGINT;
BEGIN
  SET LOCAL row_security = off;
  DELETE FROM trip_points
  WHERE recorded_at < now() - make_interval(days => retention_days);
  GET DIAGNOSTICS deleted_count = ROW_COUNT;
  RETURN deleted_count;
END
$$;

CREATE OR REPLACE FUNCTION retention_purge_audit_events(retention_days INTEGER DEFAULT 90)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
  deleted_count BIGINT;
BEGIN
  SET LOCAL row_security = off;
  ALTER TABLE audit_events DISABLE TRIGGER audit_events_no_update;
  DELETE FROM audit_events
  WHERE created_at < now() - make_interval(days => retention_days);
  GET DIAGNOSTICS deleted_count = ROW_COUNT;
  ALTER TABLE audit_events ENABLE TRIGGER audit_events_no_update;
  RETURN deleted_count;
EXCEPTION
  WHEN OTHERS THEN
    ALTER TABLE audit_events ENABLE TRIGGER audit_events_no_update;
    RAISE;
END
$$;

CREATE OR REPLACE FUNCTION retention_purge_camara_dedup(retention_days INTEGER DEFAULT 7)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
  deleted_count BIGINT;
BEGIN
  SET LOCAL row_security = off;
  DELETE FROM camara_events_dedup
  WHERE received_at < now() - make_interval(days => retention_days);
  GET DIAGNOSTICS deleted_count = ROW_COUNT;
  RETURN deleted_count;
END
$$;

DROP FUNCTION IF EXISTS auth_get_setup_state();
DROP FUNCTION IF EXISTS auth_get_owner_for_login();
DROP FUNCTION IF EXISTS auth_create_owner_bootstrap(UUID, TEXT, TEXT, JSONB, TIMESTAMPTZ);
DROP FUNCTION IF EXISTS auth_get_session_by_token_hash(BYTEA);
DROP FUNCTION IF EXISTS auth_get_session_by_id(UUID);
DROP FUNCTION IF EXISTS auth_save_ceremony(TEXT, TEXT, UUID, BYTEA, BOOLEAN, JSONB, TIMESTAMPTZ);
DROP FUNCTION IF EXISTS auth_take_ceremony(TEXT);
DROP FUNCTION IF EXISTS auth_get_device_by_enrollment_token_hash(BYTEA);
DROP FUNCTION IF EXISTS auth_get_device_by_id(UUID);
DROP FUNCTION IF EXISTS camara_try_claim_event(TEXT, TEXT, UUID, BYTEA);
DROP FUNCTION IF EXISTS camara_release_event(TEXT, TEXT);
DROP FUNCTION IF EXISTS camara_is_enrichment_granted(UUID);

GRANT EXECUTE ON FUNCTION
  retention_purge_trip_points(INTEGER),
  retention_purge_audit_events(INTEGER),
  retention_purge_camara_dedup(INTEGER)
TO PUBLIC;

DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'geo_app') THEN
    EXECUTE 'REVOKE ALL ON ALL TABLES IN SCHEMA public FROM geo_app';
    EXECUTE 'REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM geo_app';
    EXECUTE 'REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM geo_app';
    EXECUTE 'REVOKE USAGE ON SCHEMA public FROM geo_app';
    EXECUTE 'DROP OWNED BY geo_app';
    -- The role is cluster-wide. Drop it only when no other database still grants it.
    IF NOT EXISTS (
      SELECT 1 FROM pg_shdepend s
      JOIN pg_roles r ON r.oid = s.refobjid
      WHERE r.rolname = 'geo_app'
    ) THEN
      EXECUTE 'DROP ROLE geo_app';
    END IF;
  END IF;
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'geo_maintenance') THEN
    EXECUTE 'REVOKE ALL ON ALL TABLES IN SCHEMA public FROM geo_maintenance';
    EXECUTE 'REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM geo_maintenance';
    EXECUTE 'REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM geo_maintenance';
    EXECUTE 'REVOKE USAGE ON SCHEMA public FROM geo_maintenance';
    EXECUTE 'DROP OWNED BY geo_maintenance';
    IF NOT EXISTS (
      SELECT 1 FROM pg_shdepend s
      JOIN pg_roles r ON r.oid = s.refobjid
      WHERE r.rolname = 'geo_maintenance'
    ) THEN
      EXECUTE 'DROP ROLE geo_maintenance';
    END IF;
  END IF;
END
$$;
