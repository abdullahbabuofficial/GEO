# GEO Sentinel — Database

**Engine:** PostgreSQL 16+ with PostGIS and TimescaleDB  
**Access:** pgx from Go services; RLS by `owner_id`  
**Migrations:** `database/migrations` via `make migrate`

---

## 1. Principles

1. Single-owner product; every owner-scoped row carries `owner_id`.
2. **Live coordinates are not stored in Postgres.**
3. Trip points are durable only under an explicit recording session.
4. Sensitive fields use application-level encryption (`FIELD_ENCRYPTION_KEY`).
5. Audit events form a hash chain; tamper evidence is operationally critical.
6. Retention jobs enforce defaults: trips 7d, audit 90d, backups 7d.

---

## 2. Roles & RLS

| DB role | Use |
|---|---|
| `geo_migrator` | DDL migrations only. Must be superuser or BYPASSRLS so `auth_*` SECURITY DEFINER lookups can set `row_security=off` under FORCE RLS. The runtime role is not this role. |
| `geo_app` | Runtime DML from services |
| `geo_readonly` | Break-glass analytics (no PII dumps) |

Row Level Security:

- Enable RLS on all tables with `owner_id`.
- Policy: `owner_id = current_setting('app.current_owner_id')::uuid` (`current_owner_id()`).
- Services `SET LOCAL app.current_owner_id` (via `set_config(..., true)`) inside each request transaction.
- Runtime connects as `geo_app` (`rolsuper` false, `rolbypassrls` false). Migrations use the owner role.
- Admin audit/backup tables may use elevated role with explicit checks in application code **and** RLS where applicable.
- `camara_events_dedup` is global (not owner-partitioned) but stores no raw coordinates; access restricted to `camara-bridge` / admin.

---

## 3. Tables

### 3.1 `owners`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `display_name` | `text` | |
| `created_at` | `timestamptz` | |
| `updated_at` | `timestamptz` | |
| `bootstrap_completed_at` | `timestamptz` | NOT NULL after setup |
| `theme_preference` | `text` | `dark` \| `light` \| `system` |
| `settings` | `jsonb` | Non-secret prefs |

Constraints: at most one owner row in v1 (enforced by application + partial unique guard).

### 3.2 `webauthn_credentials`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK → owners | RLS |
| `credential_id` | `bytea` UNIQUE | |
| `public_key` | `bytea` | |
| `attestation_type` | `text` | |
| `aaguid` | `bytea` | |
| `sign_count` | `bigint` | |
| `backup_eligible` | `boolean` | |
| `backup_state` | `boolean` | |
| `friendly_name` | `text` | |
| `created_at` | `timestamptz` | |
| `last_used_at` | `timestamptz` | |
| `revoked_at` | `timestamptz` | nullable |

### 3.3 `recovery_codes`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `code_hash` | `bytea` | Argon2id/bcrypt hash only |
| `created_at` | `timestamptz` | |
| `used_at` | `timestamptz` | nullable |
| `expires_at` | `timestamptz` | optional |

Never store plaintext codes.

### 3.4 `sessions`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `token_hash` | `bytea` UNIQUE | Hash of session secret |
| `created_at` | `timestamptz` | |
| `expires_at` | `timestamptz` | |
| `revoked_at` | `timestamptz` | |
| `ip_hash` | `bytea` | Optional salted hash |
| `user_agent_hash` | `bytea` | Optional |
| `step_up_expires_at` | `timestamptz` | Admin FIDO2 step-up |

### 3.5 `devices`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `label` | `text` | |
| `platform` | `text` | `android` \| `ios` \| `web` \| `simulator` |
| `status` | `text` | `pending` \| `active` \| `revoked` |
| `device_public_key` | `bytea` | Enrollment material |
| `enrollment_secret_enc` | `bytea` | Encrypted; cleared after confirm |
| `last_seen_at` | `timestamptz` | From ingest (no coords) |
| `created_at` | `timestamptz` | |
| `revoked_at` | `timestamptz` | |

### 3.6 `geofences`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `name` | `text` | |
| `description` | `text` | |
| `geometry` | `geography(Polygon,4326)` | PostGIS |
| `center` | `geography(Point,4326)` | For circle UX |
| `radius_m` | `double precision` | Nullable if polygon |
| `triggers` | `text[]` | `enter`, `exit` |
| `enabled` | `boolean` | |
| `created_at` | `timestamptz` | |
| `updated_at` | `timestamptz` | |
| `deleted_at` | `timestamptz` | Soft delete |

Indexes: GIST on `geometry`.

### 3.7 `trips`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `device_id` | `uuid` FK → devices | |
| `status` | `text` | `recording` \| `paused` \| `stopped` |
| `started_at` | `timestamptz` | |
| `ended_at` | `timestamptz` | |
| `distance_m` | `double precision` | |
| `point_count` | `integer` | |
| `retention_until` | `timestamptz` | Default start+7d |
| `created_at` | `timestamptz` | |

### 3.8 `trip_points` (Timescale hypertable)

| Column | Type | Notes |
|---|---|---|
| `time` | `timestamptz` NOT NULL | Partition key |
| `trip_id` | `uuid` NOT NULL | |
| `owner_id` | `uuid` NOT NULL | RLS |
| `device_id` | `uuid` NOT NULL | |
| `geom` | `geography(Point,4326)` | |
| `accuracy_m` | `real` | |
| `speed_mps` | `real` | |
| `heading_deg` | `real` | |
| `altitude_m` | `real` | |
| `recorded_at` | `timestamptz` | Device clock |
| `received_at` | `timestamptz` | Server clock |

```sql
SELECT create_hypertable('trip_points', 'time');
```

Composite index `(trip_id, time DESC)`.

### 3.9 `alerts_active`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `device_id` | `uuid` | |
| `geofence_id` | `uuid` | nullable |
| `kind` | `text` | `geofence_enter` \| `geofence_exit` \| `trust` \| `system` |
| `severity` | `text` | `info` \| `warning` \| `critical` |
| `title` | `text` | |
| `body` | `text` | No raw coordinates required |
| `payload` | `jsonb` | Redacted metadata |
| `created_at` | `timestamptz` | |
| `acked_at` | `timestamptz` | |
| `dismissed_at` | `timestamptz` | |

### 3.10 `consents`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `purpose` | `text` | e.g. `live_tracking`, `trip_recording`, `camara_enrichment` |
| `granted` | `boolean` | |
| `version` | `text` | Policy version |
| `granted_at` | `timestamptz` | |
| `revoked_at` | `timestamptz` | |

Unique `(owner_id, purpose)` where active.

### 3.11 `audit_events` (hash chain)

| Column | Type | Notes |
|---|---|---|
| `id` | `bigserial` PK | Monotonic |
| `owner_id` | `uuid` | Nullable for system |
| `at` | `timestamptz` | |
| `actor` | `text` | `owner` \| `system` \| `device` \| `camara` |
| `action` | `text` | Stable verb |
| `resource_type` | `text` | |
| `resource_id` | `text` | |
| `ip_hash` | `bytea` | |
| `meta` | `jsonb` | Redacted |
| `prev_hash` | `bytea` | Previous row hash |
| `row_hash` | `bytea` | SHA-256 of canonical payload + prev_hash |

Retention: **90 days** (job deletes older rows only after chain checkpoint export if configured).

### 3.12 `camara_subscriptions`

| Column | Type | Notes |
|---|---|---|
| `id` | `uuid` PK | |
| `owner_id` | `uuid` FK | RLS |
| `device_id` | `uuid` | |
| `external_id` | `text` | Carrier subscription id |
| `event_type` | `text` | |
| `status` | `text` | `active` \| `paused` \| `revoked` |
| `mode` | `text` | `simulator` \| `provider` |
| `created_at` | `timestamptz` | |
| `updated_at` | `timestamptz` | |

### 3.13 `camara_events_dedup`

| Column | Type | Notes |
|---|---|---|
| `event_id` | `text` PK | CloudEvent `id` |
| `received_at` | `timestamptz` | |
| `subscription_id` | `uuid` | nullable |
| `event_type` | `text` | |
| `payload_hash` | `bytea` | No raw location blob retained long-term |

TTL/cleanup: retain dedup keys ≥ 7 days (align with replay window).

---

## 4. Encryption fields

| Field | Method |
|---|---|
| `devices.enrollment_secret_enc` | AES-GCM with `FIELD_ENCRYPTION_KEY` |
| Future MSISDN / external ids | AES-GCM; never log plaintext |
| Session / recovery | Store **hashes only** |

Key rotation: dual-key unwrap window documented in RUNBOOK.

---

## 5. Retention policies

| Data | Default retention | Mechanism |
|---|---|---|
| Live Redis | 90 seconds | TTL |
| Trip points / trips | **7 days** (`retention_until`) | Scheduled job |
| Audit events | **90 days** | Scheduled job + optional export |
| Backups | **7 days** | Object storage lifecycle |
| CAMARA dedup | ≥ 7 days | Scheduled job |
| Alerts dismissed | 30 days (soft) | Job |
| Revoked devices | Keep metadata; wipe secrets immediately | On revoke |

Owner may shorten trip retention in `/app/privacy`; may not extend beyond deployment max without config change.

---

## 6. Migrations & fixtures

- Forward-only SQL in `database/migrations`.
- Fixtures in `database/fixtures` for local/demo (no production secrets).
- Every migration that adds owner data must include RLS policies in the same change.

---

## 7. What must never be in Postgres

- Live-only coordinates (Redis only).
- Passkey private keys (client-held).
- Plaintext recovery codes.
- Raw CAMARA payloads containing unnecessary PII beyond retention need.
