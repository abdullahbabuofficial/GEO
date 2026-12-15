-- 009_rls.sql
-- Row-level security scoped by owner_id via app.current_owner_id.

-- Helper: current owner from session GUC (set by API with SET LOCAL).
CREATE OR REPLACE FUNCTION current_owner_id()
RETURNS UUID
LANGUAGE sql
STABLE
AS $$
  SELECT NULLIF(current_setting('app.current_owner_id', true), '')::uuid;
$$;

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
    'camara_events_dedup'
  ]
  LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
  END LOOP;
END
$$;

-- owners: row id must match current owner
DROP POLICY IF EXISTS owners_isolation ON owners;
CREATE POLICY owners_isolation ON owners
  USING (id = current_owner_id())
  WITH CHECK (id = current_owner_id());

DROP POLICY IF EXISTS webauthn_credentials_isolation ON webauthn_credentials;
CREATE POLICY webauthn_credentials_isolation ON webauthn_credentials
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS recovery_codes_isolation ON recovery_codes;
CREATE POLICY recovery_codes_isolation ON recovery_codes
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS sessions_isolation ON sessions;
CREATE POLICY sessions_isolation ON sessions
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS devices_isolation ON devices;
CREATE POLICY devices_isolation ON devices
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS geofences_isolation ON geofences;
CREATE POLICY geofences_isolation ON geofences
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS trips_isolation ON trips;
CREATE POLICY trips_isolation ON trips
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS trip_points_isolation ON trip_points;
CREATE POLICY trip_points_isolation ON trip_points
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS alerts_isolation ON alerts;
CREATE POLICY alerts_isolation ON alerts
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS consents_isolation ON consents;
CREATE POLICY consents_isolation ON consents
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS audit_events_isolation ON audit_events;
CREATE POLICY audit_events_isolation ON audit_events
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS camara_subscriptions_isolation ON camara_subscriptions;
CREATE POLICY camara_subscriptions_isolation ON camara_subscriptions
  USING (owner_id = current_owner_id())
  WITH CHECK (owner_id = current_owner_id());

DROP POLICY IF EXISTS camara_events_dedup_isolation ON camara_events_dedup;
CREATE POLICY camara_events_dedup_isolation ON camara_events_dedup
  USING (owner_id IS NULL OR owner_id = current_owner_id())
  WITH CHECK (owner_id IS NULL OR owner_id = current_owner_id());
