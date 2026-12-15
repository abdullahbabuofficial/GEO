-- 012_auth_definer_bypass.sql
-- auth_* lookups are SECURITY DEFINER and must see rows even when FORCE ROW
-- LEVEL SECURITY applies to the function owner. row_security=off is effective
-- only when that owner is a superuser or has BYPASSRLS (the migration role).
-- The runtime role geo_app is neither, and does not own these functions.

ALTER FUNCTION auth_owner_exists() SET row_security = off;
ALTER FUNCTION auth_setup_completed_at() SET row_security = off;
ALTER FUNCTION auth_primary_owner() SET row_security = off;
ALTER FUNCTION auth_session_by_token_hash(bytea) SET row_security = off;
ALTER FUNCTION auth_session_by_id(uuid) SET row_security = off;
ALTER FUNCTION auth_credential_by_id(bytea) SET row_security = off;
ALTER FUNCTION auth_device_by_id(uuid) SET row_security = off;
ALTER FUNCTION auth_device_by_enrollment_hash(bytea) SET row_security = off;
ALTER FUNCTION auth_take_ceremony(uuid) SET row_security = off;
