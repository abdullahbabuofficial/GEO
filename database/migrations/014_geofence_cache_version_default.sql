-- 014_geofence_cache_version_default.sql
-- Databases that already applied 013 before the column default existed still
-- reject inserts that omit cache_version, including database/fixtures/seed_dev.sql.

ALTER TABLE geofences
  ALTER COLUMN cache_version SET DEFAULT nextval('geofence_cache_version_seq');
