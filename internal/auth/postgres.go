package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// OpenStore returns a MemoryStore when DATABASE_URL is unset.
// When DATABASE_URL is configured, it fails closed and returns ErrDBUnavailable
// if connecting, pinging, or probing the schema fails (never falls back to memory).
func OpenStore(ctx context.Context) (Store, *pgxpool.Pool, error) {
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		return NewMemoryStore(), nil, nil
	}
	pool, err := newAppPool(ctx, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrDBUnavailable, err)
	}
	if err := pingWithBackoff(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("%w: %v", ErrDBUnavailable, err)
	}
	probeCtx, probeCancel := startupProbeContext(ctx)
	defer probeCancel()
	var ok bool
	err = pool.QueryRow(probeCtx, `SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name = 'owners'
	)`).Scan(&ok)
	if err != nil || !ok {
		pool.Close()
		if err == nil {
			err = errors.New("owners table does not exist")
		}
		return nil, nil, fmt.Errorf("%w: %v", ErrDBUnavailable, err)
	}
	var super, bypass bool
	err = pool.QueryRow(probeCtx, `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&super, &bypass)
	if err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("%w: role lookup failed: %v", ErrDBUnavailable, err)
	}
	if super || bypass {
		pool.Close()
		return nil, nil, fmt.Errorf("%w: %w", ErrDBUnavailable, ErrRoleBypassesRLS)
	}
	return NewPostgresStore(pool), pool, nil
}

// PostgresStore is a pgxpool-backed Store enforcing RLS via app.current_owner_id
// and using narrow SECURITY DEFINER helpers for pre-authentication lookups.
type PostgresStore struct {
	pool          *pgxpool.Pool
	admitMu       sync.Mutex
	ceremonyRates map[string]*ceremonyRate
	ceremonyLive  map[string]Ceremony
}

// NewPostgresStore constructs a PostgresStore backed by pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// newAppPool builds a pool that clears app.current_owner_id before a connection
// returns to the pool. SET LOCAL dies with the transaction; a session-level
// set_config would otherwise leak to the next request on the same connection.
func newAppPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if cfg.MaxConns < 4 {
		cfg.MaxConns = 4
	}
	cfg.AfterRelease = func(conn *pgx.Conn) bool {
		resetCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, err := conn.Exec(resetCtx, `SELECT set_config('app.current_owner_id', '', false)`)
		return err == nil
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

const startupProbeTimeout = 5 * time.Second

// startupProbeContext bounds the schema and role checks. core-api calls
// OpenStore with context.Background(), so those queries need their own deadline.
func startupProbeContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, startupProbeTimeout)
}

// pingWithBackoff retries the first connection so a slow Postgres start does
// not fail the process closed on the first attempt. Every attempt failing
// still returns an error.
func pingWithBackoff(ctx context.Context, pool *pgxpool.Pool) error {
	delays := []time.Duration{0, 200 * time.Millisecond, 400 * time.Millisecond, 800 * time.Millisecond, time.Second, 2 * time.Second, 2 * time.Second}
	var last error
	for _, delay := range delays {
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
		last = pool.Ping(pingCtx)
		cancel()
		if last == nil {
			return nil
		}
	}
	return last
}

func (p *PostgresStore) withOwnerTx(ctx context.Context, ownerID string, fn func(pgx.Tx) error) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func deviceStatusToSQL(status string) string {
	switch status {
	case DeviceActive:
		return "enrolled"
	case DeviceRevoked:
		return "revoked"
	default:
		return "pending"
	}
}

func deviceStatusFromSQL(state string) string {
	switch state {
	case "enrolled":
		return DeviceActive
	case "revoked", "expired":
		return DeviceRevoked
	default:
		return DevicePending
	}
}

func marshalJSONObject(m map[string]any) ([]byte, error) {
	if len(m) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(m)
}

func unmarshalJSONObject(raw []byte) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (p *PostgresStore) GetSetupState(ctx context.Context) (SetupState, error) {
	var ownerID string
	var completedAt *time.Time
	err := p.pool.QueryRow(ctx, `SELECT owner_id, bootstrap_completed_at FROM auth_get_setup_state()`).
		Scan(&ownerID, &completedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SetupState{Completed: false}, nil
	}
	if err != nil {
		return SetupState{}, err
	}
	if completedAt == nil {
		return SetupState{Completed: false}, nil
	}
	return SetupState{Completed: true, CompletedAt: completedAt}, nil
}

func (p *PostgresStore) MarkSetupCompleted(ctx context.Context, at time.Time) error {
	var ownerID string
	var existingCompleted *time.Time
	err := p.pool.QueryRow(ctx, `SELECT owner_id, bootstrap_completed_at FROM auth_get_setup_state()`).
		Scan(&ownerID, &existingCompleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if existingCompleted != nil {
		return ErrAlreadySetup
	}
	ts := at.UTC()
	return p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE owners
			SET bootstrap_used = TRUE,
			    bootstrap_completed_at = $1,
			    updated_at = $1
			WHERE id = $2 AND bootstrap_completed_at IS NULL
		`, ts, ownerID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrAlreadySetup
		}
		return nil
	})
}

func (p *PostgresStore) CreateOwner(ctx context.Context, owner Owner) error {
	settingsJSON, err := marshalJSONObject(owner.Settings)
	if err != nil {
		return err
	}
	theme := owner.ThemePreference
	if theme == "" {
		theme = "system"
	}
	_, err = p.pool.Exec(ctx,
		`SELECT auth_create_owner_bootstrap($1, $2, $3, $4, $5)`,
		owner.ID, owner.DisplayName, theme, settingsJSON, owner.BootstrapCompletedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrAlreadySetup
		}
		return err
	}
	return nil
}

func (p *PostgresStore) GetOwner(ctx context.Context) (*Owner, error) {
	var o Owner
	var settingsRaw []byte
	err := p.pool.QueryRow(ctx, `
		SELECT id, display_name, created_at, updated_at, bootstrap_completed_at, theme_preference, settings
		FROM auth_get_owner_for_login()
	`).Scan(&o.ID, &o.DisplayName, &o.CreatedAt, &o.UpdatedAt, &o.BootstrapCompletedAt, &o.ThemePreference, &settingsRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.Settings = unmarshalJSONObject(settingsRaw)
	return &o, nil
}

func (p *PostgresStore) GetOwnerByID(ctx context.Context, id string) (*Owner, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	var o Owner
	var settingsRaw []byte
	err := p.withOwnerTx(ctx, id, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, display_name, created_at, updated_at, bootstrap_completed_at, theme_preference, settings
			FROM owners
			WHERE id = $1
		`, id).Scan(&o.ID, &o.DisplayName, &o.CreatedAt, &o.UpdatedAt, &o.BootstrapCompletedAt, &o.ThemePreference, &settingsRaw)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	o.Settings = unmarshalJSONObject(settingsRaw)
	return &o, nil
}

func (p *PostgresStore) UpdateOwner(ctx context.Context, owner Owner) error {
	settingsJSON, err := marshalJSONObject(owner.Settings)
	if err != nil {
		return err
	}
	updatedAt := owner.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	return p.withOwnerTx(ctx, owner.ID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE owners
			SET display_name = $1,
			    theme_preference = $2,
			    settings = $3,
			    updated_at = $4
			WHERE id = $5
		`, owner.DisplayName, owner.ThemePreference, settingsJSON, updatedAt.UTC(), owner.ID)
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
	createdAt := cred.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	return p.withOwnerTx(ctx, cred.OwnerID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO webauthn_credentials (
				id, owner_id, credential_id, public_key, attestation_type, aaguid,
				sign_count, backup_eligible, backup_state, nickname,
				created_at, last_used_at, revoked_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		`,
			cred.ID, cred.OwnerID, cred.CredentialID, cred.PublicKey, cred.AttestationType, cred.AAGUID,
			int64(cred.SignCount), cred.BackupEligible, cred.BackupState, cred.FriendlyName,
			createdAt.UTC(), cred.LastUsedAt, cred.RevokedAt,
		)
		if err == nil {
			return nil
		}
		if !isUniqueViolation(err) {
			return err
		}
		// COMMIT of the aborted transaction is ErrTxCommitRollback, not 23505.
		// Keep the conflict so callers return 409 instead of 503.
		commitErr := tx.Commit(ctx)
		if commitErr != nil {
			return fmt.Errorf("%w: %w", ErrConflict, commitErr)
		}
		return fmt.Errorf("%w: %w", ErrConflict, err)
	})
}

func (p *PostgresStore) ListCredentials(ctx context.Context, ownerID string) ([]Credential, error) {
	out := make([]Credential, 0)
	err := p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, owner_id, credential_id, public_key, COALESCE(attestation_type, ''),
			       aaguid, sign_count, backup_eligible, backup_state, COALESCE(nickname, ''),
			       created_at, last_used_at, revoked_at
			FROM webauthn_credentials
			WHERE owner_id = $1 AND revoked_at IS NULL
			ORDER BY created_at ASC
		`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Credential
			var signCount int64
			if err := rows.Scan(
				&c.ID, &c.OwnerID, &c.CredentialID, &c.PublicKey, &c.AttestationType,
				&c.AAGUID, &signCount, &c.BackupEligible, &c.BackupState, &c.FriendlyName,
				&c.CreatedAt, &c.LastUsedAt, &c.RevokedAt,
			); err != nil {
				return err
			}
			c.SignCount = uint32(signCount)
			out = append(out, c)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *PostgresStore) GetCredentialByCredentialID(ctx context.Context, credentialID []byte) (*Credential, error) {
	owner, err := p.GetOwner(ctx)
	if err != nil {
		return nil, err
	}
	var c Credential
	var signCount int64
	err = p.withOwnerTx(ctx, owner.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, owner_id, credential_id, public_key, COALESCE(attestation_type, ''),
			       aaguid, sign_count, backup_eligible, backup_state, COALESCE(nickname, ''),
			       created_at, last_used_at, revoked_at
			FROM webauthn_credentials
			WHERE credential_id = $1
			LIMIT 1
		`, credentialID).Scan(
			&c.ID, &c.OwnerID, &c.CredentialID, &c.PublicKey, &c.AttestationType,
			&c.AAGUID, &signCount, &c.BackupEligible, &c.BackupState, &c.FriendlyName,
			&c.CreatedAt, &c.LastUsedAt, &c.RevokedAt,
		)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.SignCount = uint32(signCount)
	return &c, nil
}

func (p *PostgresStore) UpdateCredentialSignCount(ctx context.Context, ownerID string, credentialID []byte, signCount uint32, usedAt time.Time) error {
	return p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE webauthn_credentials
			SET sign_count = $1, last_used_at = $2
			WHERE owner_id = $3 AND credential_id = $4 AND revoked_at IS NULL
			  AND (sign_count < $1 OR (sign_count = 0 AND $1 = 0))
		`, int64(signCount), usedAt.UTC(), ownerID, credentialID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrUnauthorized
		}
		return nil
	})
}

func (p *PostgresStore) SaveRecoveryCodes(ctx context.Context, codes []RecoveryCode) error {
	if len(codes) == 0 {
		return nil
	}
	ownerID := codes[0].OwnerID
	return p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		for _, rc := range codes {
			createdAt := rc.CreatedAt
			if createdAt.IsZero() {
				createdAt = time.Now().UTC()
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO recovery_codes (id, owner_id, code_hash, used_at, expires_at, created_at)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, rc.ID, rc.OwnerID, rc.CodeHash, rc.UsedAt, rc.ExpiresAt, createdAt.UTC()); err != nil {
				return err
			}
		}
		return nil
	})
}

func (p *PostgresStore) ConsumeRecoveryCode(ctx context.Context, ownerID string, plaintext string) error {
	return p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, code_hash
			FROM recovery_codes
			WHERE owner_id = $1
			  AND used_at IS NULL
			  AND (expires_at IS NULL OR expires_at > now())
			FOR UPDATE
		`, ownerID)
		if err != nil {
			return err
		}
		type candidate struct {
			id   string
			hash []byte
		}
		var list []candidate
		for rows.Next() {
			var c candidate
			if err := rows.Scan(&c.id, &c.hash); err != nil {
				rows.Close()
				return err
			}
			list = append(list, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, c := range list {
			if bcrypt.CompareHashAndPassword(c.hash, []byte(plaintext)) == nil {
				tag, err := tx.Exec(ctx, `
					UPDATE recovery_codes
					SET used_at = $1
					WHERE id = $2 AND used_at IS NULL
				`, time.Now().UTC(), c.id)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 1 {
					return nil
				}
			}
		}
		return ErrInvalidRecovery
	})
}

func (p *PostgresStore) CreateSession(ctx context.Context, session Session) error {
	createdAt := session.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	return p.withOwnerTx(ctx, session.OwnerID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO sessions (
				id, owner_id, token_hash, ip_hash, user_agent_hash,
				expires_at, revoked_at, step_up_expires_at, refresh_token_hash, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		`,
			session.ID, session.OwnerID, session.TokenHash, session.IPHash, session.UserAgentHash,
			session.ExpiresAt.UTC(), session.RevokedAt, session.StepUpExpiresAt, session.RefreshTokenHash, createdAt.UTC(),
		)
		return err
	})
}

func scanSession(row pgx.Row) (*Session, error) {
	var s Session
	err := row.Scan(
		&s.ID, &s.OwnerID, &s.TokenHash, &s.CreatedAt, &s.ExpiresAt, &s.RevokedAt,
		&s.IPHash, &s.UserAgentHash, &s.StepUpExpiresAt, &s.RefreshTokenHash,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (p *PostgresStore) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	return scanSession(p.pool.QueryRow(ctx, `
		SELECT id, owner_id, token_hash, created_at, expires_at, revoked_at,
		       ip_hash, user_agent_hash, step_up_expires_at, refresh_token_hash
		FROM auth_get_session_by_token_hash($1)
	`, tokenHash))
}

func (p *PostgresStore) GetSessionByID(ctx context.Context, id string) (*Session, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	return scanSession(p.pool.QueryRow(ctx, `
		SELECT id, owner_id, token_hash, created_at, expires_at, revoked_at,
		       ip_hash, user_agent_hash, step_up_expires_at, refresh_token_hash
		FROM auth_get_session_by_id($1)
	`, id))
}

func (p *PostgresStore) ListSessions(ctx context.Context, ownerID string) ([]Session, error) {
	out := make([]Session, 0)
	err := p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, owner_id, token_hash, created_at, expires_at, revoked_at,
			       ip_hash, user_agent_hash, step_up_expires_at, refresh_token_hash
			FROM sessions
			WHERE owner_id = $1 AND revoked_at IS NULL
			ORDER BY created_at DESC
		`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s Session
			if err := rows.Scan(
				&s.ID, &s.OwnerID, &s.TokenHash, &s.CreatedAt, &s.ExpiresAt, &s.RevokedAt,
				&s.IPHash, &s.UserAgentHash, &s.StepUpExpiresAt, &s.RefreshTokenHash,
			); err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *PostgresStore) RevokeSession(ctx context.Context, id string) error {
	sess, err := p.GetSessionByID(ctx, id)
	if err != nil {
		return err
	}
	return p.withOwnerTx(ctx, sess.OwnerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE sessions
			SET revoked_at = $1
			WHERE id = $2
		`, time.Now().UTC(), id)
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
	return p.withOwnerTx(ctx, sess.OwnerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE sessions
			SET token_hash = $1, refresh_token_hash = $2, expires_at = $3
			WHERE id = $4
		`, newTokenHash, newRefreshHash, expiresAt.UTC(), id)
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
	return p.withOwnerTx(ctx, sess.OwnerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE sessions
			SET step_up_expires_at = $1
			WHERE id = $2
		`, expiresAt.UTC(), sessionID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) ClearStepUp(ctx context.Context, sessionID string) error {
	sess, err := p.GetSessionByID(ctx, sessionID)
	if err != nil {
		return err
	}
	return p.withOwnerTx(ctx, sess.OwnerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE sessions
			SET step_up_expires_at = NULL
			WHERE id = $1
		`, sessionID)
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
	p.admitMu.Lock()
	defer p.admitMu.Unlock()
	if p.ceremonyRates == nil {
		p.ceremonyRates = make(map[string]*ceremonyRate)
		p.ceremonyLive = make(map[string]Ceremony)
	}
	prev, had := p.ceremonyLive[c.ID]
	if err := gateCeremony(p.ceremonyRates, p.ceremonyLive, c, time.Now().UTC()); err != nil {
		return err
	}
	var ownerIDPtr *string
	if c.OwnerID != "" {
		oid := c.OwnerID
		ownerIDPtr = &oid
	}
	sessionData := c.SessionData
	if len(sessionData) == 0 {
		sessionData = []byte("{}")
	}
	_, err := p.pool.Exec(ctx,
		`SELECT auth_save_ceremony($1, $2, $3, $4, $5, $6, $7)`,
		c.ID, string(c.Kind), ownerIDPtr, c.Challenge, c.StepUp, sessionData, c.ExpiresAt.UTC(),
	)
	if err != nil {
		if had {
			p.ceremonyLive[c.ID] = prev
		} else {
			delete(p.ceremonyLive, c.ID)
		}
		return err
	}
	return nil
}

func (p *PostgresStore) TakeCeremony(ctx context.Context, id string) (*Ceremony, error) {
	var c Ceremony
	var kind string
	var ownerIDPtr *string
	err := p.pool.QueryRow(ctx, `
		SELECT id, kind, owner_id, challenge, step_up, session_data, expires_at
		FROM auth_take_ceremony($1)
	`, id).Scan(&c.ID, &kind, &ownerIDPtr, &c.Challenge, &c.StepUp, &c.SessionData, &c.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCeremonyExpired
	}
	if err != nil {
		return nil, err
	}
	c.Kind = CeremonyKind(kind)
	if ownerIDPtr != nil {
		c.OwnerID = *ownerIDPtr
	}
	if time.Now().UTC().After(c.ExpiresAt) {
		return nil, ErrCeremonyExpired
	}
	p.admitMu.Lock()
	delete(p.ceremonyLive, c.ID)
	p.admitMu.Unlock()
	return &c, nil
}

func scanDeviceRow(row pgx.Row) (*Device, error) {
	var d Device
	var state string
	err := row.Scan(
		&d.ID, &d.OwnerID, &d.Label, &d.Platform, &state,
		&d.EnrollmentSecretHash, &d.EnrollmentTokenExp,
		&d.DevicePublicKey, &d.DeviceTokenHash, &d.IngestSecret,
		&d.LastSeenAt, &d.CreatedAt, &d.RevokedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.Status = deviceStatusFromSQL(state)
	return &d, nil
}

func (p *PostgresStore) CreateDevice(ctx context.Context, d Device) error {
	createdAt := d.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	return p.withOwnerTx(ctx, d.OwnerID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO devices (
				id, owner_id, name, platform, enrollment_state,
				enrollment_token_hash, enrollment_token_expires_at,
				public_key, device_token_hash, ingest_secret,
				last_seen_at, created_at, revoked_at
			) VALUES ($1,$2,$3,$4,$5::device_enrollment_state,$6,$7,$8,$9,$10,$11,$12,$13)
		`,
			d.ID, d.OwnerID, d.Label, d.Platform, deviceStatusToSQL(d.Status),
			d.EnrollmentSecretHash, d.EnrollmentTokenExp,
			d.DevicePublicKey, d.DeviceTokenHash, d.IngestSecret,
			d.LastSeenAt, createdAt.UTC(), d.RevokedAt,
		)
		return err
	})
}

func (p *PostgresStore) GetDevice(ctx context.Context, id string) (*Device, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, ErrNotFound
	}
	return scanDeviceRow(p.pool.QueryRow(ctx, `
		SELECT id, owner_id, name, platform, enrollment_state::text,
		       enrollment_token_hash, enrollment_token_expires_at,
		       public_key, device_token_hash, ingest_secret,
		       last_seen_at, created_at, revoked_at
		FROM auth_get_device_by_id($1)
	`, id))
}

func (p *PostgresStore) ListDevices(ctx context.Context, ownerID string) ([]Device, error) {
	out := make([]Device, 0)
	err := p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, owner_id, name, platform, enrollment_state::text,
			       enrollment_token_hash, enrollment_token_expires_at,
			       public_key, device_token_hash, ingest_secret,
			       last_seen_at, created_at, revoked_at
			FROM devices
			WHERE owner_id = $1
			ORDER BY created_at DESC
		`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d Device
			var state string
			if err := rows.Scan(
				&d.ID, &d.OwnerID, &d.Label, &d.Platform, &state,
				&d.EnrollmentSecretHash, &d.EnrollmentTokenExp,
				&d.DevicePublicKey, &d.DeviceTokenHash, &d.IngestSecret,
				&d.LastSeenAt, &d.CreatedAt, &d.RevokedAt,
			); err != nil {
				return err
			}
			d.Status = deviceStatusFromSQL(state)
			out = append(out, d)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *PostgresStore) UpdateDevice(ctx context.Context, d Device) error {
	sqlState := deviceStatusToSQL(d.Status)
	return p.withOwnerTx(ctx, d.OwnerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE devices
			SET name = $1,
			    platform = $2,
			    enrollment_state = $3::device_enrollment_state,
			    enrollment_token_hash = $4,
			    enrollment_token_expires_at = $5,
			    public_key = $6,
			    device_token_hash = $7,
			    ingest_secret = $8,
			    last_seen_at = $9,
			    revoked_at = $10,
			    enrolled_at = CASE WHEN $3 = 'enrolled' AND enrolled_at IS NULL THEN now() ELSE enrolled_at END,
			    updated_at = now()
			WHERE id = $11 AND owner_id = $12
		`,
			d.Label, d.Platform, sqlState,
			d.EnrollmentSecretHash, d.EnrollmentTokenExp,
			d.DevicePublicKey, d.DeviceTokenHash, d.IngestSecret,
			d.LastSeenAt, d.RevokedAt, d.ID, d.OwnerID,
		)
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
	return scanDeviceRow(p.pool.QueryRow(ctx, `
		SELECT id, owner_id, name, platform, enrollment_state::text,
		       enrollment_token_hash, enrollment_token_expires_at,
		       public_key, device_token_hash, ingest_secret,
		       last_seen_at, created_at, revoked_at
		FROM auth_get_device_by_enrollment_token_hash($1)
	`, tokenHash))
}

func (p *PostgresStore) UpsertConsent(ctx context.Context, c Consent) error {
	now := time.Now().UTC()
	id := c.ID
	if id == "" {
		id = uuid.NewString()
	}
	version := c.Version
	if version == "" {
		version = "1"
	}
	createdAt := c.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	grantedAt := c.GrantedAt
	revokedAt := c.RevokedAt
	if c.Granted {
		if grantedAt == nil {
			t := now
			grantedAt = &t
		}
		revokedAt = nil
	} else {
		if revokedAt == nil {
			t := now
			revokedAt = &t
		}
	}
	return p.withOwnerTx(ctx, c.OwnerID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO consents (
				id, owner_id, device_id, scope, granted,
				granted_at, revoked_at, note, created_at, updated_at
			) VALUES ($1, $2, NULL, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (owner_id, scope) WHERE device_id IS NULL DO UPDATE SET
				granted = EXCLUDED.granted,
				granted_at = CASE
					WHEN EXCLUDED.granted THEN COALESCE(EXCLUDED.granted_at, now())
					ELSE consents.granted_at
				END,
				revoked_at = CASE
					WHEN EXCLUDED.granted THEN NULL
					ELSE COALESCE(EXCLUDED.revoked_at, now())
				END,
				note = EXCLUDED.note,
				updated_at = EXCLUDED.updated_at
		`, id, c.OwnerID, c.Purpose, c.Granted, grantedAt, revokedAt, version, createdAt.UTC(), now)
		return err
	})
}

func (p *PostgresStore) GetConsent(ctx context.Context, ownerID, purpose string) (*Consent, error) {
	var c Consent
	err := p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, owner_id, scope, granted, granted_at, revoked_at,
			       COALESCE(NULLIF(note, ''), '1'), created_at, updated_at
			FROM consents
			WHERE owner_id = $1 AND scope = $2 AND device_id IS NULL
			LIMIT 1
		`, ownerID, purpose).Scan(
			&c.ID, &c.OwnerID, &c.Purpose, &c.Granted, &c.GrantedAt,
			&c.RevokedAt, &c.Version, &c.CreatedAt, &c.UpdatedAt,
		)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (p *PostgresStore) ListConsents(ctx context.Context, ownerID string) ([]Consent, error) {
	out := make([]Consent, 0)
	err := p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, owner_id, scope, granted, granted_at, revoked_at,
			       COALESCE(NULLIF(note, ''), '1'), created_at, updated_at
			FROM consents
			WHERE owner_id = $1 AND device_id IS NULL
			ORDER BY scope ASC
		`, ownerID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Consent
			if err := rows.Scan(
				&c.ID, &c.OwnerID, &c.Purpose, &c.Granted, &c.GrantedAt,
				&c.RevokedAt, &c.Version, &c.CreatedAt, &c.UpdatedAt,
			); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *PostgresStore) RevokeConsent(ctx context.Context, ownerID, purpose string) error {
	now := time.Now().UTC()
	return p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE consents
			SET granted = FALSE, revoked_at = $1, updated_at = $1
			WHERE owner_id = $2 AND scope = $3 AND device_id IS NULL
		`, now, ownerID, purpose)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (p *PostgresStore) IsConsentGranted(ctx context.Context, ownerID, purpose string) (bool, error) {
	var granted bool
	err := p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM consents
				WHERE owner_id = $1
				  AND scope = $2
				  AND device_id IS NULL
				  AND granted = TRUE
				  AND revoked_at IS NULL
			)
		`, ownerID, purpose).Scan(&granted)
	})
	if err != nil {
		return false, err
	}
	return granted, nil
}

func (p *PostgresStore) AppendAuditEvent(ctx context.Context, evt AuditEvent) (*AuditEvent, error) {
	cp := cloneAuditEvent(evt)
	if cp.Actor == "" {
		cp.Actor = "system"
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	cp.CreatedAt = cp.CreatedAt.UTC().Truncate(time.Microsecond)
	if cp.Metadata == nil {
		cp.Metadata = map[string]any{}
	}
	metaJSON, err := marshalJSONObject(cp.Metadata)
	if err != nil {
		return nil, err
	}
	// Re-unmarshal into canonical map so hash matches round-tripped JSONB values.
	cp.Metadata = unmarshalJSONObject(metaJSON)

	err = p.withOwnerTx(ctx, cp.OwnerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('audit_chain:' || $1))`, cp.OwnerID); err != nil {
			return err
		}
		var prevHash []byte
		err := tx.QueryRow(ctx, `
			SELECT hash FROM audit_events
			WHERE owner_id = $1
			ORDER BY id DESC
			LIMIT 1
		`, cp.OwnerID).Scan(&prevHash)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if errors.Is(err, pgx.ErrNoRows) {
			prevHash = nil
		}
		cp.PrevHash = prevHash
		cp.Hash = ComputeAuditEventHash(cp.PrevHash, cp)

		return tx.QueryRow(ctx, `
			INSERT INTO audit_events (
				owner_id, actor, action, resource_type, resource_id,
				metadata, prev_hash, hash, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			RETURNING id
		`,
			cp.OwnerID, cp.Actor, cp.Action, cp.ResourceType, cp.ResourceID,
			metaJSON, cp.PrevHash, cp.Hash, cp.CreatedAt,
		).Scan(&cp.ID)
	})
	if err != nil {
		return nil, err
	}
	out := cloneAuditEvent(cp)
	return &out, nil
}

func (p *PostgresStore) ListAuditEvents(ctx context.Context, ownerID string, limit int) ([]AuditEvent, bool, error) {
	events, _, valid, err := p.ListAuditEventsPage(ctx, ownerID, limit, 0)
	return events, valid, err
}

func (p *PostgresStore) ListAuditEventsPage(ctx context.Context, ownerID string, limit int, beforeID int64) ([]AuditEvent, int64, bool, error) {
	fetchedDesc := make([]AuditEvent, 0)
	err := p.withOwnerTx(ctx, ownerID, func(tx pgx.Tx) error {
		var (
			rows pgx.Rows
			err  error
		)
		if limit > 0 {
			rows, err = tx.Query(ctx, `
				SELECT id, owner_id, actor, action, COALESCE(resource_type, ''),
				       COALESCE(resource_id, ''), metadata, prev_hash, hash, created_at
				FROM audit_events
				WHERE owner_id = $1 AND ($2::bigint = 0 OR id < $2)
				ORDER BY id DESC
				LIMIT $3
			`, ownerID, beforeID, limit+1)
		} else {
			rows, err = tx.Query(ctx, `
				SELECT id, owner_id, actor, action, COALESCE(resource_type, ''),
				       COALESCE(resource_id, ''), metadata, prev_hash, hash, created_at
				FROM audit_events
				WHERE owner_id = $1 AND ($2::bigint = 0 OR id < $2)
				ORDER BY id DESC
			`, ownerID, beforeID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ev AuditEvent
			var metaRaw []byte
			if err := rows.Scan(
				&ev.ID, &ev.OwnerID, &ev.Actor, &ev.Action, &ev.ResourceType,
				&ev.ResourceID, &metaRaw, &ev.PrevHash, &ev.Hash, &ev.CreatedAt,
			); err != nil {
				return err
			}
			ev.Metadata = unmarshalJSONObject(metaRaw)
			ev.CreatedAt = ev.CreatedAt.UTC()
			fetchedDesc = append(fetchedDesc, ev)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, false, err
	}

	includesGenesis := limit <= 0 || len(fetchedDesc) <= limit
	asc := make([]AuditEvent, len(fetchedDesc))
	for i := range fetchedDesc {
		asc[len(fetchedDesc)-1-i] = fetchedDesc[i]
	}
	valid := VerifyAuditChain(asc, includesGenesis)

	var nextCursor int64
	if limit > 0 && len(fetchedDesc) > limit {
		fetchedDesc = fetchedDesc[:limit]
		nextCursor = fetchedDesc[limit-1].ID
	}
	return fetchedDesc, nextCursor, valid, nil
}

// Ensure PostgresStore implements Store and AuditPager.
var (
	_ Store      = (*PostgresStore)(nil)
	_ AuditPager = (*PostgresStore)(nil)
)
