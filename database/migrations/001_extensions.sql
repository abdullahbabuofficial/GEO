-- 001_extensions.sql
-- Required and optional extensions for GEO Sentinel.

CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- TimescaleDB is optional; skip gracefully when the extension is unavailable.
DO $$
BEGIN
  CREATE EXTENSION IF NOT EXISTS timescaledb CASCADE;
EXCEPTION
  WHEN OTHERS THEN
    RAISE NOTICE 'timescaledb not available; continuing without hypertables (%): %', SQLSTATE, SQLERRM;
END
$$;
