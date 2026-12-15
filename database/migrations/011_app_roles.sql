-- migrate:no-transaction
-- Runtime roles. geo_app is the only role services may use: NOSUPERUSER and
-- NOBYPASSRLS so FORCE ROW LEVEL SECURITY applies. Passwords are local-dev
-- defaults; rotate them outside this file in any shared environment.
-- geo_migrator is not created here: extensions (PostGIS) require a superuser,
-- and scripts/migrate.go connects with DATABASE_URL for DDL.

CREATE ROLE geo_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD 'geo_app_dev_change_me';

CREATE ROLE geo_readonly LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD 'geo_readonly_dev_change_me';

GRANT USAGE ON SCHEMA public TO geo_app;

GRANT USAGE ON SCHEMA public TO geo_readonly;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO geo_app;

GRANT SELECT ON ALL TABLES IN SCHEMA public TO geo_readonly;

GRANT USAGE ON ALL SEQUENCES IN SCHEMA public TO geo_app;

GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO geo_app;

GRANT USAGE ON TYPE geofence_shape TO geo_app;
