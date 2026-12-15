-- 012_roles_rls_retention.sql
-- Least-privilege runtime/maintenance roles, RLS on new tables, tightened CAMARA dedup RLS,
-- narrow SECURITY DEFINER pre-auth/bridge helpers, and safe audit retention purge.

-- 1. Enable and FORCE RLS on new tables with strict owner isolation.
ALTER TABLE webauthn_ceremonies ENABLE ROW LEVEL SECURITY;
ALTER TABLE webauthn_ceremonies FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS webauthn_ceremonies_isolation ON webauthn_ceremonies;
CREATE POLICY webauthn_ceremonies_isolation ON webauthn_ceremonies
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

ALTER TABLE camara_evidence ENABLE ROW LEVEL SECURITY;
ALTER TABLE camara_evidence FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS camara_evidence_isolation ON camara_evidence;
CREATE POLICY camara_evidence_isolation ON camara_evidence
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

-- 2. Tighten camara_events_dedup RLS: disallow reading/writing NULL-owner rows directly.
-- camara-bridge performs cross-owner/pre-lookup dedup via camara_try_claim_event().
DROP POLICY IF EXISTS camara_events_dedup_isolation ON camara_events_dedup;
CREATE POLICY camara_events_dedup_isolation ON camara_events_dedup
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

-- 3. Create non-superuser, non-BYPASSRLS roles idempotently.
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'geo_app') THEN
    CREATE ROLE geo_app LOGIN PASSWORD 'geo_app_dev_change_me'
      NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  ELSE
    ALTER ROLE geo_app
      NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  END IF;

  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'geo_maintenance') THEN
    CREATE ROLE geo_maintenance LOGIN PASSWORD 'geo_maint_dev_change_me'
      NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  ELSE
    ALTER ROLE geo_maintenance
      NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
  END IF;
END
$$;

-- 4. Least-privilege table & sequence grants for geo_app and geo_maintenance.
GRANT USAGE ON SCHEMA public TO geo_app;
GRANT USAGE ON SCHEMA public TO geo_maintenance;

REVOKE ALL ON ALL TABLES IN SCHEMA public FROM geo_app;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA public FROM geo_app;

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE
  owners,
  webauthn_credentials,
  recovery_codes,
  sessions,
  webauthn_ceremonies,
  devices,
  geofences,
  trips,
  trip_points,
  alerts,
  consents,
  camara_subscriptions,
  camara_events_dedup,
  camara_evidence
TO geo_app;

-- audit_events is strictly append-only for geo_app (no UPDATE or DELETE privileges).
GRANT SELECT, INSERT ON TABLE audit_events TO geo_app;
GRANT USAGE, SELECT ON SEQUENCE audit_events_id_seq TO geo_app;

GRANT EXECUTE ON FUNCTION current_owner_id() TO geo_app;

-- 5. Narrow SECURITY DEFINER pre-auth & CAMARA bridge lookup helpers.
-- Each function sets search_path = public and row_security = off in a nested GUC frame
-- (automatically restored on function return so subsequent RLS queries in the same
-- transaction continue enforcing RLS for geo_app).

CREATE OR REPLACE FUNCTION auth_get_setup_state()
RETURNS TABLE(owner_id UUID, bootstrap_completed_at TIMESTAMPTZ)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN QUERY
  SELECT o.id, o.bootstrap_completed_at
  FROM owners o
  ORDER BY o.created_at ASC
  LIMIT 1;
END
$$;

CREATE OR REPLACE FUNCTION auth_get_owner_for_login()
RETURNS TABLE(
  id UUID,
  display_name TEXT,
  created_at TIMESTAMPTZ,
  updated_at TIMESTAMPTZ,
  bootstrap_completed_at TIMESTAMPTZ,
  theme_preference TEXT,
  settings JSONB
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN QUERY
  SELECT
    o.id,
    o.display_name,
    o.created_at,
    o.updated_at,
    o.bootstrap_completed_at,
    o.theme_preference,
    o.settings
  FROM owners o
  ORDER BY o.created_at ASC
  LIMIT 1;
END
$$;

CREATE OR REPLACE FUNCTION auth_create_owner_bootstrap(
  p_id UUID,
  p_display_name TEXT,
  p_theme TEXT,
  p_settings JSONB,
  p_completed_at TIMESTAMPTZ
)
RETURNS VOID
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  PERFORM pg_advisory_xact_lock(hashtext('geo_sentinel_owner_bootstrap'));

  IF EXISTS (SELECT 1 FROM owners) THEN
    RAISE EXCEPTION 'owner already exists; registration is disabled after bootstrap'
      USING ERRCODE = '23505';
  END IF;

  INSERT INTO owners (
    id,
    display_name,
    bootstrap_used,
    bootstrap_completed_at,
    theme_preference,
    settings
  ) VALUES (
    COALESCE(p_id, gen_random_uuid()),
    p_display_name,
    (p_completed_at IS NOT NULL),
    p_completed_at,
    COALESCE(NULLIF(p_theme, ''), 'system'),
    COALESCE(p_settings, '{}'::jsonb)
  );
END
$$;

CREATE OR REPLACE FUNCTION auth_get_session_by_token_hash(p_token_hash BYTEA)
RETURNS TABLE(
  id UUID,
  owner_id UUID,
  token_hash BYTEA,
  created_at TIMESTAMPTZ,
  expires_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  ip_hash BYTEA,
  user_agent_hash BYTEA,
  step_up_expires_at TIMESTAMPTZ,
  refresh_token_hash BYTEA
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN QUERY
  SELECT
    s.id,
    s.owner_id,
    s.token_hash,
    s.created_at,
    s.expires_at,
    s.revoked_at,
    s.ip_hash,
    s.user_agent_hash,
    s.step_up_expires_at,
    s.refresh_token_hash
  FROM sessions s
  WHERE s.token_hash = p_token_hash
  LIMIT 1;
END
$$;

CREATE OR REPLACE FUNCTION auth_get_session_by_id(p_id UUID)
RETURNS TABLE(
  id UUID,
  owner_id UUID,
  token_hash BYTEA,
  created_at TIMESTAMPTZ,
  expires_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  ip_hash BYTEA,
  user_agent_hash BYTEA,
  step_up_expires_at TIMESTAMPTZ,
  refresh_token_hash BYTEA
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN QUERY
  SELECT
    s.id,
    s.owner_id,
    s.token_hash,
    s.created_at,
    s.expires_at,
    s.revoked_at,
    s.ip_hash,
    s.user_agent_hash,
    s.step_up_expires_at,
    s.refresh_token_hash
  FROM sessions s
  WHERE s.id = p_id
  LIMIT 1;
END
$$;

CREATE OR REPLACE FUNCTION auth_save_ceremony(
  p_id TEXT,
  p_kind TEXT,
  p_owner_id UUID,
  p_challenge BYTEA,
  p_step_up BOOLEAN,
  p_session_data JSONB,
  p_expires_at TIMESTAMPTZ
)
RETURNS VOID
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  INSERT INTO webauthn_ceremonies (
    id,
    kind,
    owner_id,
    challenge,
    step_up,
    session_data,
    expires_at
  ) VALUES (
    p_id,
    p_kind,
    p_owner_id,
    p_challenge,
    COALESCE(p_step_up, FALSE),
    COALESCE(p_session_data, '{}'::jsonb),
    p_expires_at
  )
  ON CONFLICT (id) DO UPDATE
    SET kind = EXCLUDED.kind,
        owner_id = EXCLUDED.owner_id,
        challenge = EXCLUDED.challenge,
        step_up = EXCLUDED.step_up,
        session_data = EXCLUDED.session_data,
        expires_at = EXCLUDED.expires_at;
END
$$;

CREATE OR REPLACE FUNCTION auth_take_ceremony(p_id TEXT)
RETURNS TABLE(
  id TEXT,
  kind TEXT,
  owner_id UUID,
  challenge BYTEA,
  step_up BOOLEAN,
  session_data JSONB,
  expires_at TIMESTAMPTZ
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN QUERY
  DELETE FROM webauthn_ceremonies wc
  WHERE wc.id = p_id
  RETURNING
    wc.id,
    wc.kind,
    wc.owner_id,
    wc.challenge,
    wc.step_up,
    wc.session_data,
    wc.expires_at;
END
$$;

CREATE OR REPLACE FUNCTION auth_get_device_by_enrollment_token_hash(p_token_hash BYTEA)
RETURNS TABLE(
  id UUID,
  owner_id UUID,
  name TEXT,
  platform TEXT,
  enrollment_state TEXT,
  enrollment_token_hash BYTEA,
  enrollment_token_expires_at TIMESTAMPTZ,
  public_key BYTEA,
  device_token_hash BYTEA,
  ingest_secret BYTEA,
  last_seen_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN QUERY
  SELECT
    d.id,
    d.owner_id,
    d.name,
    d.platform,
    d.enrollment_state::text,
    d.enrollment_token_hash,
    d.enrollment_token_expires_at,
    d.public_key,
    d.device_token_hash,
    d.ingest_secret,
    d.last_seen_at,
    d.created_at,
    d.revoked_at
  FROM devices d
  WHERE d.enrollment_token_hash = p_token_hash
  LIMIT 1;
END
$$;

CREATE OR REPLACE FUNCTION auth_get_device_by_id(p_id UUID)
RETURNS TABLE(
  id UUID,
  owner_id UUID,
  name TEXT,
  platform TEXT,
  enrollment_state TEXT,
  enrollment_token_hash BYTEA,
  enrollment_token_expires_at TIMESTAMPTZ,
  public_key BYTEA,
  device_token_hash BYTEA,
  ingest_secret BYTEA,
  last_seen_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN QUERY
  SELECT
    d.id,
    d.owner_id,
    d.name,
    d.platform,
    d.enrollment_state::text,
    d.enrollment_token_hash,
    d.enrollment_token_expires_at,
    d.public_key,
    d.device_token_hash,
    d.ingest_secret,
    d.last_seen_at,
    d.created_at,
    d.revoked_at
  FROM devices d
  WHERE d.id = p_id
  LIMIT 1;
END
$$;

CREATE OR REPLACE FUNCTION camara_try_claim_event(
  p_provider TEXT,
  p_event_id TEXT,
  p_owner_id UUID,
  p_payload_hash BYTEA
)
RETURNS BOOLEAN
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
DECLARE
  inserted_rows INTEGER;
BEGIN
  SET LOCAL row_security = off;
  INSERT INTO camara_events_dedup (provider, event_id, owner_id, payload_hash)
  VALUES (
    COALESCE(NULLIF(p_provider, ''), 'simulator'),
    p_event_id,
    p_owner_id,
    p_payload_hash
  )
  ON CONFLICT (provider, event_id) DO NOTHING;
  GET DIAGNOSTICS inserted_rows = ROW_COUNT;
  RETURN inserted_rows > 0;
END
$$;

CREATE OR REPLACE FUNCTION camara_is_enrichment_granted(p_owner_id UUID)
RETURNS BOOLEAN
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  RETURN EXISTS (
    SELECT 1
    FROM consents c
    WHERE c.owner_id = p_owner_id
      AND c.scope = 'camara_enrichment'
      AND c.device_id IS NULL
      AND c.granted = TRUE
      AND c.revoked_at IS NULL
  );
END
$$;

CREATE OR REPLACE FUNCTION camara_release_event(
  p_provider TEXT,
  p_event_id TEXT
)
RETURNS VOID
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
BEGIN
  SET LOCAL row_security = off;
  DELETE FROM camara_events_dedup
  WHERE provider = COALESCE(NULLIF(p_provider, ''), 'simulator')
    AND event_id = p_event_id;
END
$$;

-- Restrict SECURITY DEFINER pre-auth & bridge functions to geo_app only.
REVOKE ALL ON FUNCTION
  auth_get_setup_state(),
  auth_get_owner_for_login(),
  auth_create_owner_bootstrap(UUID, TEXT, TEXT, JSONB, TIMESTAMPTZ),
  auth_get_session_by_token_hash(BYTEA),
  auth_get_session_by_id(UUID),
  auth_save_ceremony(TEXT, TEXT, UUID, BYTEA, BOOLEAN, JSONB, TIMESTAMPTZ),
  auth_take_ceremony(TEXT),
  auth_get_device_by_enrollment_token_hash(BYTEA),
  auth_get_device_by_id(UUID),
  camara_try_claim_event(TEXT, TEXT, UUID, BYTEA),
  camara_release_event(TEXT, TEXT),
  camara_is_enrichment_granted(UUID)
FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
  auth_get_setup_state(),
  auth_get_owner_for_login(),
  auth_create_owner_bootstrap(UUID, TEXT, TEXT, JSONB, TIMESTAMPTZ),
  auth_get_session_by_token_hash(BYTEA),
  auth_get_session_by_id(UUID),
  auth_save_ceremony(TEXT, TEXT, UUID, BYTEA, BOOLEAN, JSONB, TIMESTAMPTZ),
  auth_take_ceremony(TEXT),
  auth_get_device_by_enrollment_token_hash(BYTEA),
  auth_get_device_by_id(UUID),
  camara_try_claim_event(TEXT, TEXT, UUID, BYTEA),
  camara_release_event(TEXT, TEXT),
  camara_is_enrichment_granted(UUID)
TO geo_app;

-- 6. Safe append-only trigger & transaction-scoped retention purge for audit_events.
-- Replaces unsafe ALTER TABLE audit_events DISABLE TRIGGER with a session-local GUC guard.
CREATE OR REPLACE FUNCTION audit_events_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  IF TG_OP = 'DELETE' AND current_setting('app.retention_purge', true) = 'on' THEN
    RETURN OLD;
  END IF;
  RAISE EXCEPTION 'audit_events is append-only';
END
$$;

CREATE OR REPLACE FUNCTION retention_purge_audit_events(retention_days INTEGER DEFAULT 90)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
SET row_security = off
AS $$
DECLARE
  deleted_count BIGINT;
BEGIN
  SET LOCAL row_security = off;
  SET LOCAL app.retention_purge = 'on';
  DELETE FROM audit_events
  WHERE created_at < now() - make_interval(days => retention_days);
  GET DIAGNOSTICS deleted_count = ROW_COUNT;
  RETURN deleted_count;
END
$$;

COMMENT ON FUNCTION retention_purge_audit_events(INTEGER) IS
  'Deletes audit_events older than retention_days (default 90) using transaction-local app.retention_purge guard without disabling triggers.';

-- Restrict retention purge functions to geo_maintenance only.
REVOKE ALL ON FUNCTION
  retention_purge_trip_points(INTEGER),
  retention_purge_audit_events(INTEGER),
  retention_purge_camara_dedup(INTEGER)
FROM PUBLIC;

GRANT EXECUTE ON FUNCTION
  retention_purge_trip_points(INTEGER),
  retention_purge_audit_events(INTEGER),
  retention_purge_camara_dedup(INTEGER)
TO geo_maintenance;
