package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// ErrDBUnavailable is returned when DATABASE_URL is set and Postgres cannot
// serve auth. Callers must fail closed (HTTP 503). Do not substitute memory.
var ErrDBUnavailable = errors.New("database unavailable")

// ErrRoleBypassesRLS means the runtime role is a superuser or has BYPASSRLS.
// Startup must exit. Serving 503 would leave liveness green while a later
// config change could connect with row level security bypassed.
var ErrRoleBypassesRLS = errors.New("runtime role bypasses row level security")

// singleOwnerLock serializes bootstrap so two setups cannot both insert.
const singleOwnerLock int64 = 714202

// OpenStore uses Postgres when DATABASE_URL is set and the database is usable.
// An empty DATABASE_URL selects the memory store (tests and local runs without
// a database). A set URL that cannot be pinged, has no schema, or uses a
// superuser / BYPASSRLS role returns ErrDBUnavailable and does not fall back
// to memory. Live coordinates are not stored here.
func OpenStore(ctx context.Context) (Store, *pgxpool.Pool, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return NewMemoryStore(), nil, nil
	}
	pool, err := newPool(ctx, dsn)
	if err != nil {
		log.Printf("postgres open: invalid database url")
		return nil, nil, fmt.Errorf("%w: invalid database url", ErrDBUnavailable)
	}
	if err := pingWithBackoff(ctx, pool); err != nil {
		pool.Close()
		log.Printf("postgres open: ping failed after retries")
		return nil, nil, fmt.Errorf("%w: ping failed", ErrDBUnavailable)
	}
	var ready bool
	err = pool.QueryRow(ctx, `SELECT
		EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'owners'
		)
		AND EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'sessions' AND column_name = 'step_up_expires_at'
		)
		AND EXISTS (
			SELECT 1 FROM pg_proc p
			JOIN pg_namespace n ON n.oid = p.pronamespace
			WHERE n.nspname = 'public' AND p.proname = 'auth_session_by_token_hash'
		)`).Scan(&ready)
	if err != nil || !ready {
		pool.Close()
		log.Printf("postgres open: schema missing")
		return nil, nil, fmt.Errorf("%w: schema missing", ErrDBUnavailable)
	}
	var super, bypass bool
	err = pool.QueryRow(ctx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&super, &bypass)
	if err != nil {
		pool.Close()
		log.Printf("postgres open: role lookup failed")
		return nil, nil, fmt.Errorf("%w: role lookup failed", ErrDBUnavailable)
	}
	if super || bypass {
		pool.Close()
		log.Printf("postgres open: runtime role bypasses row level security")
		return nil, nil, fmt.Errorf("%w: %w", ErrDBUnavailable, ErrRoleBypassesRLS)
	}
	return &PostgresStore{pool: pool}, pool, nil
}

// pingWithBackoff retries the first connection so a slow bridge or a Postgres
// process that is up a moment after the container starts does not stick the
// process on an unavailable store. It still fails closed when every attempt fails.
func pingWithBackoff(ctx context.Context, pool *pgxpool.Pool) error {
	delays := []time.Duration{0, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, time.Second, 2 * time.Second, 2 * time.Second}
	for i, delay := range delays {
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err := pool.Ping(pingCtx)
		cancel()
		if err == nil {
			if i > 0 {
				log.Printf("postgres open: ping succeeded on attempt %d", i+1)
			}
			return nil
		}
		log.Printf("postgres open: ping attempt %d failed", i+1)
	}
	return ErrDBUnavailable
}

func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if cfg.MaxConns < 4 {
		cfg.MaxConns = 4
	}
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = 2 * time.Second
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET TIME ZONE 'UTC'`)
		return err
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// PostgresStore is the pgx Store. Every method hits SQL. There is no memory fallback.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore wraps an existing pool (tests, or a process that already connected).
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (p *PostgresStore) querier(ctx context.Context) Querier {
	if tx := TxFromContext(ctx); tx != nil {
		return tx
	}
	return p.pool
}

func (p *PostgresStore) withOwner(ctx context.Context, ownerID string, fn func(context.Context, Querier) error) error {
	return ExecInOwnerTx(ctx, p.pool, ownerID, fn)
}

func (p *PostgresStore) GetSetupState(ctx context.Context) (SetupState, error) {
	var completedAt *time.Time
	err := p.querier(ctx).QueryRow(ctx, `SELECT auth_setup_completed_at()`).Scan(&completedAt)
	if err != nil {
		return SetupState{}, mapDBErr(err)
	}
	if completedAt == nil {
		return SetupState{}, nil
	}
	return SetupState{Completed: true, CompletedAt: completedAt}, nil
}

func (p *PostgresStore) MarkSetupCompleted(ctx context.Context, at time.Time) error {
	owner, err := p.GetOwner(ctx)
	if err != nil {
		return err
	}
	return p.withOwner(ctx, owner.ID, func(ctx context.Context, q Querier) error {
		tag, err := q.Exec(ctx, `
			UPDATE owners
			SET bootstrap_completed_at = $2, bootstrap_used = TRUE, updated_at = $2
			WHERE id = $1::uuid
		`, owner.ID, at.UTC())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) CreateOwner(ctx context.Context, owner Owner) error {
	return p.withOwner(ctx, owner.ID, func(ctx context.Context, q Querier) error {
		if _, err := q.Exec(ctx, `SELECT pg_advisory_xact_lock($1::bigint)`, singleOwnerLock); err != nil {
			return err
		}
		var exists bool
		if err := q.QueryRow(ctx, `SELECT auth_owner_exists()`).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrAlreadySetup
		}
		settings, err := marshalSettings(owner.Settings)
		if err != nil {
			return err
		}
		theme := owner.ThemePreference
		if theme == "" {
			theme = "system"
		}
		created := owner.CreatedAt.UTC()
		if owner.CreatedAt.IsZero() {
			created = time.Now().UTC()
		}
		updated := owner.UpdatedAt.UTC()
		if owner.UpdatedAt.IsZero() {
			updated = created
		}
		var completed any
		used := false
		if owner.BootstrapCompletedAt != nil {
			completed = owner.BootstrapCompletedAt.UTC()
			used = true
		}
		_, err = q.Exec(ctx, `
			INSERT INTO owners (
				id, display_name, bootstrap_used, bootstrap_completed_at,
				theme_preference, settings, created_at, updated_at
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6::jsonb, $7, $8
			)
		`, owner.ID, owner.DisplayName, used, completed, theme, string(settings), created, updated)
		return err
	})
}

func (p *PostgresStore) GetOwner(ctx context.Context) (*Owner, error) {
	row := p.querier(ctx).QueryRow(ctx, `
		SELECT id::text, display_name, bootstrap_completed_at, theme_preference, settings, created_at, updated_at
		FROM auth_primary_owner()
	`)
	return scanOwner(row)
}

func (p *PostgresStore) GetOwnerByID(ctx context.Context, id string) (*Owner, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	var owner *Owner
	err := p.withOwner(ctx, id, func(ctx context.Context, q Querier) error {
		row := q.QueryRow(ctx, `
			SELECT id::text, display_name, bootstrap_completed_at, theme_preference, settings, created_at, updated_at
			FROM owners WHERE id = $1::uuid
		`, id)
		var err error
		owner, err = scanOwner(row)
		return err
	})
	if err != nil {
		return nil, err
	}
	return owner, nil
}

func (p *PostgresStore) UpdateOwner(ctx context.Context, owner Owner) error {
	settings, err := marshalSettings(owner.Settings)
	if err != nil {
		return err
	}
	theme := owner.ThemePreference
	if theme == "" {
		theme = "system"
	}
	updated := owner.UpdatedAt.UTC()
	if owner.UpdatedAt.IsZero() {
		updated = time.Now().UTC()
	}
	return p.withOwner(ctx, owner.ID, func(ctx context.Context, q Querier) error {
		tag, err := q.Exec(ctx, `
			UPDATE owners
			SET display_name = $2, theme_preference = $3, settings = $4::jsonb, updated_at = $5
			WHERE id = $1::uuid
		`, owner.ID, owner.DisplayName, theme, string(settings), updated)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) SaveCredential(ctx context.Context, cred Credential) error {
	return p.withOwner(ctx, cred.OwnerID, func(ctx context.Context, q Querier) error {
		created := cred.CreatedAt.UTC()
		if cred.CreatedAt.IsZero() {
			created = time.Now().UTC()
		}
		nickname := cred.FriendlyName
		// Compare-and-set on the row id. A non-zero counter must increase.
		// Zero staying zero is allowed (authenticators with no counter).
		// ON CONFLICT WHERE makes the check and the write one statement.
		tag, err := q.Exec(ctx, `
			INSERT INTO webauthn_credentials (
				id, owner_id, credential_id, public_key, attestation_type, aaguid,
				sign_count, backup_eligible, backup_state, nickname, created_at, last_used_at, revoked_at
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13
			)
			ON CONFLICT (id) DO UPDATE SET
				owner_id = EXCLUDED.owner_id,
				credential_id = EXCLUDED.credential_id,
				public_key = EXCLUDED.public_key,
				attestation_type = EXCLUDED.attestation_type,
				aaguid = EXCLUDED.aaguid,
				sign_count = EXCLUDED.sign_count,
				backup_eligible = EXCLUDED.backup_eligible,
				backup_state = EXCLUDED.backup_state,
				nickname = EXCLUDED.nickname,
				created_at = EXCLUDED.created_at,
				last_used_at = EXCLUDED.last_used_at,
				revoked_at = EXCLUDED.revoked_at
			WHERE webauthn_credentials.sign_count < EXCLUDED.sign_count
			   OR (webauthn_credentials.sign_count = 0 AND EXCLUDED.sign_count = 0)
		`, cred.ID, cred.OwnerID, cred.CredentialID, cred.PublicKey, nullString(cred.AttestationType),
			nullBytes(cred.AAGUID), int64(cred.SignCount), cred.BackupEligible, cred.BackupState,
			nullString(nickname), created, cred.LastUsedAt, cred.RevokedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrConflict
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrUnauthorized
		}
		return nil
	})
}

func (p *PostgresStore) ListCredentials(ctx context.Context, ownerID string) ([]Credential, error) {
	var out []Credential
	err := p.withOwner(ctx, ownerID, func(ctx context.Context, q Querier) error {
		rows, err := q.Query(ctx, `
			SELECT id::text, owner_id::text, credential_id, public_key, attestation_type, aaguid,
			       sign_count, backup_eligible, backup_state, nickname, created_at, last_used_at, revoked_at
			FROM webauthn_credentials
			WHERE owner_id = $1::uuid AND revoked_at IS NULL
			ORDER BY created_at, id
		`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCredential(rows)
			if err != nil {
				return err
			}
			out = append(out, *c)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Credential{}
	}
	return out, nil
}

func (p *PostgresStore) GetCredentialByCredentialID(ctx context.Context, credentialID []byte) (*Credential, error) {
	if len(credentialID) == 0 {
		return nil, ErrNotFound
	}
	row := p.querier(ctx).QueryRow(ctx, `
		SELECT id::text, owner_id::text, credential_id, public_key, attestation_type, aaguid,
		       sign_count, backup_eligible, backup_state, nickname, created_at, last_used_at, revoked_at
		FROM auth_credential_by_id($1)
	`, credentialID)
	return scanCredential(row)
}

func (p *PostgresStore) SaveRecoveryCodes(ctx context.Context, codes []RecoveryCode) error {
	if len(codes) == 0 {
		return nil
	}
	return p.withOwner(ctx, codes[0].OwnerID, func(ctx context.Context, q Querier) error {
		for _, rc := range codes {
			if rc.OwnerID != codes[0].OwnerID {
				return fmt.Errorf("recovery codes must share one owner")
			}
			created := rc.CreatedAt.UTC()
			if rc.CreatedAt.IsZero() {
				created = time.Now().UTC()
			}
			if _, err := q.Exec(ctx, `
				INSERT INTO recovery_codes (id, owner_id, code_hash, created_at, used_at, expires_at)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
			`, rc.ID, rc.OwnerID, rc.CodeHash, created, rc.UsedAt, rc.ExpiresAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (p *PostgresStore) ConsumeRecoveryCode(ctx context.Context, ownerID string, plaintext string) error {
	if plaintext == "" {
		return ErrInvalidRecovery
	}
	return p.withOwner(ctx, ownerID, func(ctx context.Context, q Querier) error {
		rows, err := q.Query(ctx, `
			SELECT id::text, code_hash
			FROM recovery_codes
			WHERE owner_id = $1::uuid AND used_at IS NULL
			ORDER BY created_at
		`, ownerID)
		if err != nil {
			return err
		}
		var matched string
		for rows.Next() {
			var id string
			var hash []byte
			if err := rows.Scan(&id, &hash); err != nil {
				rows.Close()
				return err
			}
			if bcrypt.CompareHashAndPassword(hash, []byte(plaintext)) == nil {
				matched = id
				break
			}
		}
		scanErr := rows.Err()
		rows.Close()
		if scanErr != nil {
			return scanErr
		}
		if matched == "" {
			return ErrInvalidRecovery
		}
		tag, err := q.Exec(ctx, `
			UPDATE recovery_codes SET used_at = $2 WHERE id = $1::uuid AND used_at IS NULL
		`, matched, time.Now().UTC())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrInvalidRecovery
		}
		return nil
	})
}

func (p *PostgresStore) CreateSession(ctx context.Context, session Session) error {
	return p.withOwner(ctx, session.OwnerID, func(ctx context.Context, q Querier) error {
		created := session.CreatedAt.UTC()
		if session.CreatedAt.IsZero() {
			created = time.Now().UTC()
		}
		_, err := q.Exec(ctx, `
			INSERT INTO sessions (
				id, owner_id, token_hash, ip_hash, user_agent_hash, expires_at, revoked_at,
				created_at, step_up_expires_at, refresh_token_hash
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10
			)
		`, session.ID, session.OwnerID, session.TokenHash, nullBytes(session.IPHash),
			nullBytes(session.UserAgentHash), session.ExpiresAt.UTC(), session.RevokedAt,
			created, session.StepUpExpiresAt, nullBytes(session.RefreshTokenHash))
		return err
	})
}

func (p *PostgresStore) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	if len(tokenHash) == 0 {
		return nil, ErrNotFound
	}
	row := p.querier(ctx).QueryRow(ctx, `
		SELECT id::text, owner_id::text, token_hash, created_at, expires_at, revoked_at,
		       ip_hash, user_agent_hash, step_up_expires_at, refresh_token_hash
		FROM auth_session_by_token_hash($1)
	`, tokenHash)
	return scanSession(row)
}

func (p *PostgresStore) GetSessionByID(ctx context.Context, id string) (*Session, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	row := p.querier(ctx).QueryRow(ctx, `
		SELECT id::text, owner_id::text, token_hash, created_at, expires_at, revoked_at,
		       ip_hash, user_agent_hash, step_up_expires_at, refresh_token_hash
		FROM auth_session_by_id($1::uuid)
	`, id)
	return scanSession(row)
}

func (p *PostgresStore) ListSessions(ctx context.Context, ownerID string) ([]Session, error) {
	var out []Session
	err := p.withOwner(ctx, ownerID, func(ctx context.Context, q Querier) error {
		rows, err := q.Query(ctx, `
			SELECT id::text, owner_id::text, token_hash, created_at, expires_at, revoked_at,
			       ip_hash, user_agent_hash, step_up_expires_at, refresh_token_hash
			FROM sessions
			WHERE owner_id = $1::uuid AND revoked_at IS NULL
			ORDER BY created_at, id
		`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			s, err := scanSession(rows)
			if err != nil {
				return err
			}
			out = append(out, *s)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Session{}
	}
	return out, nil
}

func (p *PostgresStore) RevokeSession(ctx context.Context, id string) error {
	sess, err := p.GetSessionByID(ctx, id)
	if err != nil {
		return err
	}
	return p.withOwner(ctx, sess.OwnerID, func(ctx context.Context, q Querier) error {
		tag, err := q.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE id = $1::uuid`, id, time.Now().UTC())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) RotateSession(ctx context.Context, id string, newTokenHash, newRefreshHash []byte, expiresAt time.Time) error {
	sess, err := p.GetSessionByID(ctx, id)
	if err != nil {
		return err
	}
	return p.withOwner(ctx, sess.OwnerID, func(ctx context.Context, q Querier) error {
		tag, err := q.Exec(ctx, `
			UPDATE sessions
			SET token_hash = $2, refresh_token_hash = $3, expires_at = $4
			WHERE id = $1::uuid
		`, id, newTokenHash, nullBytes(newRefreshHash), expiresAt.UTC())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) SetStepUp(ctx context.Context, sessionID string, expiresAt time.Time) error {
	sess, err := p.GetSessionByID(ctx, sessionID)
	if err != nil {
		return err
	}
	return p.withOwner(ctx, sess.OwnerID, func(ctx context.Context, q Querier) error {
		tag, err := q.Exec(ctx, `
			UPDATE sessions SET step_up_expires_at = $2 WHERE id = $1::uuid
		`, sessionID, expiresAt.UTC())
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) SaveCeremony(ctx context.Context, c Ceremony) error {
	if _, err := uuid.Parse(c.ID); err != nil {
		return fmt.Errorf("ceremony id: %w", err)
	}
	return p.withOwner(ctx, c.OwnerID, func(ctx context.Context, q Querier) error {
		_, err := q.Exec(ctx, `
			INSERT INTO webauthn_ceremonies (id, kind, owner_id, challenge, expires_at, step_up)
			VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6)
		`, c.ID, string(c.Kind), c.OwnerID, c.Challenge, c.ExpiresAt.UTC(), c.StepUp)
		return err
	})
}

func (p *PostgresStore) TakeCeremony(ctx context.Context, id string) (*Ceremony, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrCeremonyExpired
	}
	row := p.querier(ctx).QueryRow(ctx, `
		SELECT id::text, kind, owner_id::text, challenge, expires_at, step_up
		FROM auth_take_ceremony($1::uuid)
	`, id)
	var c Ceremony
	var kind string
	err := row.Scan(&c.ID, &kind, &c.OwnerID, &c.Challenge, &c.ExpiresAt, &c.StepUp)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(mapDBErr(err), ErrNotFound) {
			return nil, ErrCeremonyExpired
		}
		return nil, mapDBErr(err)
	}
	c.Kind = CeremonyKind(kind)
	if time.Now().UTC().After(c.ExpiresAt) {
		return nil, ErrCeremonyExpired
	}
	return &c, nil
}

func (p *PostgresStore) CreateDevice(ctx context.Context, d Device) error {
	return p.withOwner(ctx, d.OwnerID, func(ctx context.Context, q Querier) error {
		created := d.CreatedAt.UTC()
		if d.CreatedAt.IsZero() {
			created = time.Now().UTC()
		}
		label := d.Label
		if label == "" {
			label = "device"
		}
		platform := d.Platform
		if platform == "" {
			platform = "unknown"
		}
		state := toEnrollmentState(d.Status)
		var enrolledAt *time.Time
		if state == "enrolled" {
			enrolledAt = &created
		}
		_, err := q.Exec(ctx, `
			INSERT INTO devices (
				id, owner_id, name, platform, enrollment_state, enrollment_token_hash,
				public_key, last_seen_at, revoked_at, created_at, updated_at,
				device_token_hash, enrollment_token_expires_at, enrolled_at
			) VALUES (
				$1::uuid, $2::uuid, $3, $4, $5::device_enrollment_state, $6,
				$7, $8, $9, $10, $11, $12, $13, $14
			)
		`, d.ID, d.OwnerID, label, platform, state, nullBytes(d.EnrollmentSecretHash),
			nullBytes(d.DevicePublicKey), d.LastSeenAt, d.RevokedAt, created, created,
			nullBytes(d.DeviceTokenHash), d.EnrollmentTokenExp, enrolledAt)
		return err
	})
}

func (p *PostgresStore) GetDevice(ctx context.Context, id string) (*Device, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	row := p.querier(ctx).QueryRow(ctx, deviceSelectSQL+` FROM auth_device_by_id($1::uuid)`, id)
	return scanDevice(row)
}

func (p *PostgresStore) ListDevices(ctx context.Context, ownerID string) ([]Device, error) {
	var out []Device
	err := p.withOwner(ctx, ownerID, func(ctx context.Context, q Querier) error {
		rows, err := q.Query(ctx, deviceSelectSQL+`
			FROM devices WHERE owner_id = $1::uuid ORDER BY created_at, id
		`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			d, err := scanDevice(rows)
			if err != nil {
				return err
			}
			out = append(out, *d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Device{}
	}
	return out, nil
}

func (p *PostgresStore) UpdateDevice(ctx context.Context, d Device) error {
	label := d.Label
	if label == "" {
		label = "device"
	}
	platform := d.Platform
	if platform == "" {
		platform = "unknown"
	}
	state := toEnrollmentState(d.Status)
	return p.withOwner(ctx, d.OwnerID, func(ctx context.Context, q Querier) error {
		tag, err := q.Exec(ctx, `
			UPDATE devices SET
				name = $2,
				platform = $3,
				enrollment_state = $4::device_enrollment_state,
				enrollment_token_hash = $5,
				public_key = $6,
				last_seen_at = $7,
				revoked_at = $8,
				device_token_hash = $9,
				enrollment_token_expires_at = $10,
				updated_at = now(),
				enrolled_at = CASE
					WHEN $4::text = 'enrolled' THEN COALESCE(enrolled_at, now())
					ELSE enrolled_at
				END
			WHERE id = $1::uuid
		`, d.ID, label, platform, state, nullBytes(d.EnrollmentSecretHash),
			nullBytes(d.DevicePublicKey), d.LastSeenAt, d.RevokedAt,
			nullBytes(d.DeviceTokenHash), d.EnrollmentTokenExp)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) GetDeviceByEnrollmentTokenHash(ctx context.Context, tokenHash []byte) (*Device, error) {
	if len(tokenHash) == 0 {
		return nil, ErrNotFound
	}
	row := p.querier(ctx).QueryRow(ctx, deviceSelectSQL+` FROM auth_device_by_enrollment_hash($1)`, tokenHash)
	return scanDevice(row)
}

const deviceSelectSQL = `
	SELECT id::text, owner_id::text, name, platform, enrollment_state::text,
	       enrollment_token_hash, public_key, last_seen_at, revoked_at, created_at,
	       device_token_hash, enrollment_token_expires_at
`

func toEnrollmentState(status string) string {
	switch status {
	case DeviceActive, "enrolled":
		return "enrolled"
	case DeviceRevoked:
		return "revoked"
	case "expired":
		return "expired"
	default:
		return "pending"
	}
}

func fromEnrollmentState(state string) string {
	switch state {
	case "enrolled":
		return DeviceActive
	case "revoked":
		return DeviceRevoked
	case "expired":
		return "expired"
	default:
		return DevicePending
	}
}

type scanner interface {
	Scan(dest ...any) error
}

func scanOwner(row scanner) (*Owner, error) {
	var o Owner
	var settings []byte
	if err := row.Scan(&o.ID, &o.DisplayName, &o.BootstrapCompletedAt, &o.ThemePreference, &settings, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return nil, mapDBErr(err)
	}
	if len(settings) == 0 {
		o.Settings = map[string]any{}
	} else if err := json.Unmarshal(settings, &o.Settings); err != nil {
		return nil, err
	}
	if o.Settings == nil {
		o.Settings = map[string]any{}
	}
	return &o, nil
}

func scanCredential(row scanner) (*Credential, error) {
	var c Credential
	var attestation, nickname *string
	var signCount int64
	if err := row.Scan(
		&c.ID, &c.OwnerID, &c.CredentialID, &c.PublicKey, &attestation, &c.AAGUID,
		&signCount, &c.BackupEligible, &c.BackupState, &nickname, &c.CreatedAt, &c.LastUsedAt, &c.RevokedAt,
	); err != nil {
		return nil, mapDBErr(err)
	}
	if attestation != nil {
		c.AttestationType = *attestation
	}
	if nickname != nil {
		c.FriendlyName = *nickname
	}
	if signCount < 0 {
		signCount = 0
	}
	c.SignCount = uint32(signCount)
	return &c, nil
}

func scanSession(row scanner) (*Session, error) {
	var s Session
	if err := row.Scan(
		&s.ID, &s.OwnerID, &s.TokenHash, &s.CreatedAt, &s.ExpiresAt, &s.RevokedAt,
		&s.IPHash, &s.UserAgentHash, &s.StepUpExpiresAt, &s.RefreshTokenHash,
	); err != nil {
		return nil, mapDBErr(err)
	}
	return &s, nil
}

func scanDevice(row scanner) (*Device, error) {
	var d Device
	var state string
	if err := row.Scan(
		&d.ID, &d.OwnerID, &d.Label, &d.Platform, &state,
		&d.EnrollmentSecretHash, &d.DevicePublicKey, &d.LastSeenAt, &d.RevokedAt, &d.CreatedAt,
		&d.DeviceTokenHash, &d.EnrollmentTokenExp,
	); err != nil {
		return nil, mapDBErr(err)
	}
	d.Status = fromEnrollmentState(state)
	return &d, nil
}

func marshalSettings(m map[string]any) ([]byte, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

var _ Store = (*PostgresStore)(nil)
