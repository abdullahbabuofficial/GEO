-- 010_retention.sql
-- Retention helpers: 7-day trip points, 90-day audit events.
-- Functions use SECURITY DEFINER + SET LOCAL row_security = off so a
-- maintenance role can purge across owners despite FORCE ROW LEVEL SECURITY.

COMMENT ON TABLE trip_points IS
  'Recorded journey points. Retention target: 7 days after trip end (or recorded_at).';

COMMENT ON TABLE trips IS
  'Explicit journey recordings. Points retained ~7 days; metadata may outlive points.';

COMMENT ON TABLE audit_events IS
  'Append-only audit chain. Retention target: 90 days.';

COMMENT ON TABLE camara_events_dedup IS
  'Webhook idempotency keys. Safe to prune after a short window (e.g. 7 days).';

-- Purge trip_points older than 7 days (and orphan empty completed trips optionally).
CREATE OR REPLACE FUNCTION retention_purge_trip_points(retention_days INTEGER DEFAULT 7)
RETURNS BIGINT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
  deleted_count BIGINT;
BEGIN
  -- Bypass RLS for maintenance purge (function owner must be a privileged role).
  SET LOCAL row_security = off;
  DELETE FROM trip_points
  WHERE recorded_at < now() - make_interval(days => retention_days);
  GET DIAGNOSTICS deleted_count = ROW_COUNT;
  RETURN deleted_count;
END
$$;

COMMENT ON FUNCTION retention_purge_trip_points(INTEGER) IS
  'Deletes trip_points older than retention_days (default 7). SECURITY DEFINER bypasses RLS.';

-- Purge audit events older than 90 days.
-- Note: deleting breaks hash-chain continuity for pruned history; acceptable for retention.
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
  -- Temporarily allow DELETE for retention job (bypass append-only trigger via session role
  -- is preferred in production; here we disable the trigger for this function only).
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

COMMENT ON FUNCTION retention_purge_audit_events(INTEGER) IS
  'Deletes audit_events older than retention_days (default 90). SECURITY DEFINER bypasses RLS.';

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

COMMENT ON FUNCTION retention_purge_camara_dedup(INTEGER) IS
  'Deletes camara_events_dedup older than retention_days (default 7). SECURITY DEFINER bypasses RLS.';
