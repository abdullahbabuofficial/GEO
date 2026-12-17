-- migrate:no-transaction
-- Reverse 011_remediation_schema.sql.
-- Owner, device, geofence, trip, and consent rows that do not depend on the
-- columns added here are kept. Ceremonies and CAMARA evidence are new in 011.

DROP TABLE IF EXISTS camara_evidence;
DROP TABLE IF EXISTS webauthn_ceremonies;

DROP INDEX IF EXISTS sessions_refresh_token_hash_uidx;
ALTER TABLE sessions DROP COLUMN IF EXISTS step_up_expires_at;
ALTER TABLE sessions DROP COLUMN IF EXISTS refresh_token_hash;
ALTER TABLE sessions DROP COLUMN IF EXISTS user_agent_hash;

ALTER TABLE webauthn_credentials DROP COLUMN IF EXISTS revoked_at;
ALTER TABLE recovery_codes DROP COLUMN IF EXISTS expires_at;

DROP INDEX IF EXISTS devices_device_token_hash_uidx;
ALTER TABLE devices DROP COLUMN IF EXISTS device_token_hash;
ALTER TABLE devices DROP COLUMN IF EXISTS enrollment_token_expires_at;
ALTER TABLE devices DROP COLUMN IF EXISTS ingest_secret;

DELETE FROM consents WHERE device_id IS NULL;
DROP INDEX IF EXISTS consents_owner_scope_null_device_uidx;
ALTER TABLE consents ALTER COLUMN device_id SET NOT NULL;

DROP INDEX IF EXISTS trip_points_trip_seq_uidx;
DROP INDEX IF EXISTS trip_points_trip_idem_uidx;
ALTER TABLE trip_points DROP COLUMN IF EXISTS seq;
ALTER TABLE trip_points DROP COLUMN IF EXISTS idempotency_key;
ALTER TABLE trip_points DROP COLUMN IF EXISTS altitude_m;
