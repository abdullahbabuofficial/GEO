-- 007_audit.sql
-- Append-only audit trail with hash chaining.

CREATE TABLE IF NOT EXISTS audit_events (
  id              BIGSERIAL PRIMARY KEY,
  owner_id        UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  actor           TEXT NOT NULL DEFAULT 'system',
  action          TEXT NOT NULL,
  resource_type   TEXT,
  resource_id     TEXT,
  metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
  prev_hash       BYTEA,
  hash            BYTEA NOT NULL,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS audit_events_owner_created_idx
  ON audit_events (owner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS audit_events_action_idx
  ON audit_events (owner_id, action);

-- Block UPDATE and DELETE to keep the chain append-only.
CREATE OR REPLACE FUNCTION audit_events_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  RAISE EXCEPTION 'audit_events is append-only';
END
$$;

DROP TRIGGER IF EXISTS audit_events_no_update ON audit_events;
CREATE TRIGGER audit_events_no_update
  BEFORE UPDATE OR DELETE ON audit_events
  FOR EACH ROW
  EXECUTE PROCEDURE audit_events_append_only();
