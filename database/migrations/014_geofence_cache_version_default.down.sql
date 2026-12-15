-- Reverse 014. The column itself is removed by 013_geofence_cache_version.down.sql.

ALTER TABLE geofences ALTER COLUMN cache_version DROP DEFAULT;
