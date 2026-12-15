-- migrate:no-transaction
-- Reverse 012. Restores default row_security for the auth lookup functions.

ALTER FUNCTION auth_owner_exists() RESET row_security;
ALTER FUNCTION auth_setup_completed_at() RESET row_security;
ALTER FUNCTION auth_primary_owner() RESET row_security;
ALTER FUNCTION auth_session_by_token_hash(bytea) RESET row_security;
ALTER FUNCTION auth_session_by_id(uuid) RESET row_security;
ALTER FUNCTION auth_credential_by_id(bytea) RESET row_security;
ALTER FUNCTION auth_device_by_id(uuid) RESET row_security;
ALTER FUNCTION auth_device_by_enrollment_hash(bytea) RESET row_security;
ALTER FUNCTION auth_take_ceremony(uuid) RESET row_security;
