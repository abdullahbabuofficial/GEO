-- 005_trips.sql
-- Explicit journey recording. Live location is never stored here.

CREATE TYPE trip_status AS ENUM ('recording', 'completed', 'cancelled');

CREATE TABLE IF NOT EXISTS trips (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
  status          trip_status NOT NULL DEFAULT 'recording',
  started_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  ended_at        TIMESTAMPTZ,
  point_count     INTEGER NOT NULL DEFAULT 0,
  metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS trips_owner_idx ON trips (owner_id);
CREATE INDEX IF NOT EXISTS trips_device_idx ON trips (device_id);
CREATE INDEX IF NOT EXISTS trips_started_idx ON trips (owner_id, started_at DESC);

CREATE TABLE IF NOT EXISTS trip_points (
  trip_id         UUID NOT NULL REFERENCES trips(id) ON DELETE CASCADE,
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  recorded_at     TIMESTAMPTZ NOT NULL,
  location        GEOGRAPHY(POINT, 4326) NOT NULL,
  accuracy_m      DOUBLE PRECISION,
  speed_mps       DOUBLE PRECISION,
  heading_deg     DOUBLE PRECISION,
  confidence      REAL,
  source          TEXT NOT NULL DEFAULT 'device',
  PRIMARY KEY (trip_id, recorded_at)
);

CREATE INDEX IF NOT EXISTS trip_points_owner_time_idx
  ON trip_points (owner_id, recorded_at DESC);

CREATE INDEX IF NOT EXISTS trip_points_location_gix
  ON trip_points USING GIST (location);

-- Prefer Timescale hypertable when available; otherwise keep a timestamp index.
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'timescaledb') THEN
    PERFORM create_hypertable(
      'trip_points',
      'recorded_at',
      if_not_exists => TRUE,
      migrate_data => TRUE
    );
    RAISE NOTICE 'trip_points converted to Timescale hypertable';
  ELSE
    RAISE NOTICE 'timescaledb absent; trip_points remains a regular table';
  END IF;
EXCEPTION
  WHEN OTHERS THEN
    RAISE NOTICE 'create_hypertable skipped (%): %', SQLSTATE, SQLERRM;
END
$$;
