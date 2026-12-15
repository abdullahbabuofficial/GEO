-- 013_geofence_cache_version.sql
-- Monotonic version for the in-process geofence cache. nextval does not tie,
-- including for two statements in one transaction.

CREATE SEQUENCE IF NOT EXISTS geofence_cache_version_seq AS bigint;

ALTER TABLE geofences ADD COLUMN IF NOT EXISTS cache_version bigint;

UPDATE geofences
SET cache_version = nextval('geofence_cache_version_seq')
WHERE cache_version IS NULL;

ALTER TABLE geofences ALTER COLUMN cache_version SET NOT NULL;
ALTER TABLE geofences
  ALTER COLUMN cache_version SET DEFAULT nextval('geofence_cache_version_seq');

GRANT USAGE, SELECT ON SEQUENCE geofence_cache_version_seq TO geo_app;
