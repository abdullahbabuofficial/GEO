-- 008_camara.sql
-- CAMARA subscriptions and webhook event deduplication.

CREATE TYPE camara_subscription_status AS ENUM (
  'pending',
  'active',
  'suspended',
  'deleted'
);

CREATE TABLE IF NOT EXISTS camara_subscriptions (
  id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  owner_id          UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
  device_id         UUID REFERENCES devices(id) ON DELETE SET NULL,
  provider          TEXT NOT NULL DEFAULT 'simulator',
  external_id       TEXT,
  event_type        TEXT NOT NULL,
  status            camara_subscription_status NOT NULL DEFAULT 'pending',
  callback_url      TEXT,
  simulated         BOOLEAN NOT NULL DEFAULT TRUE,
  config            JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT camara_subscriptions_external_uidx UNIQUE (provider, external_id)
);

CREATE INDEX IF NOT EXISTS camara_subscriptions_owner_idx
  ON camara_subscriptions (owner_id);
CREATE INDEX IF NOT EXISTS camara_subscriptions_device_idx
  ON camara_subscriptions (device_id);

CREATE TABLE IF NOT EXISTS camara_events_dedup (
  event_id          TEXT NOT NULL,
  provider          TEXT NOT NULL DEFAULT 'simulator',
  owner_id          UUID REFERENCES owners(id) ON DELETE CASCADE,
  received_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  payload_hash      BYTEA,
  PRIMARY KEY (provider, event_id)
);

CREATE INDEX IF NOT EXISTS camara_events_dedup_received_idx
  ON camara_events_dedup (received_at);
