-- Reverse 013_geofence_cache_version.sql.

ALTER TABLE geofences DROP COLUMN IF EXISTS cache_version;
DROP SEQUENCE IF EXISTS geofence_cache_version_seq;
