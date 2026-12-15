-- 004_geofences.sql
-- Circle and polygon geofences with PostGIS geometry.

CREATE TYPE geofence_shape AS ENUM ('circle', 'polygon');

CREATE TABLE IF NOT EXISTS geofences (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  name            TEXT NOT NULL,
  shape           geofence_shape NOT NULL,
  -- Circle: center + radius_m; Polygon: geom holds the ring(s).
  center          GEOGRAPHY(POINT, 4326),
  radius_m        DOUBLE PRECISION,
  geom            GEOGRAPHY(POLYGON, 4326),
  active          BOOLEAN NOT NULL DEFAULT TRUE,
  metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT geofences_circle_check CHECK (
    shape <> 'circle'
    OR (center IS NOT NULL AND radius_m IS NOT NULL AND radius_m > 0)
  ),
  CONSTRAINT geofences_polygon_check CHECK (
    shape <> 'polygon' OR geom IS NOT NULL
  )
);

CREATE INDEX IF NOT EXISTS geofences_owner_idx ON geofences (owner_id);
CREATE INDEX IF NOT EXISTS geofences_active_idx
  ON geofences (owner_id) WHERE active;

CREATE INDEX IF NOT EXISTS geofences_center_gix
  ON geofences USING GIST (center)
  WHERE center IS NOT NULL;

CREATE INDEX IF NOT EXISTS geofences_geom_gix
  ON geofences USING GIST (geom)
  WHERE geom IS NOT NULL;
