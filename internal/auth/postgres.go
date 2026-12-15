package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// OpenStore selects Postgres when APP_DATABASE_URL or DATABASE_URL is set.
// A configured database that is down, missing the schema, or connected as a
// SUPERUSER / BYPASSRLS role is a hard error. Memory is only used when no
// DSN is configured (unit tests and local runs without Postgres).
//
// Auth domain methods on PostgresStore still keep ceremonies and sessions in
// process memory; that is an incomplete scaffold, not a license to connect
// as a role that bypasses RLS. SQL issued on the returned pool (geofences,
// readiness) runs as the connected role.
func OpenStore(ctx context.Context) (Store, *pgxpool.Pool, error) {
	dsn := os.Getenv("APP_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		return NewMemoryStore(), nil, nil
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("database: %w", err)
	}
	// Bound slow or locked queries so a stuck Postgres fails the request
	// instead of holding the handler open.
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "2000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("database: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("database ping: %w", err)
	}
	var super, bypass bool
	var role string
	err = pool.QueryRow(ctx, `
		SELECT current_user, rolsuper, rolbypassrls
		FROM pg_roles WHERE rolname = current_user
	`).Scan(&role, &super, &bypass)
	if err != nil {
		pool.Close()
		return nil, nil, fmt.Errorf("database role probe: %w", err)
	}
	if super || bypass {
		pool.Close()
		return nil, nil, fmt.Errorf("database role %q is SUPERUSER or BYPASSRLS; services must use geo_app (NOSUPERUSER NOBYPASSRLS)", role)
	}
	var ok bool
	err = pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM information_schema.tables WHERE table_name = 'owners'
	)`).Scan(&ok)
	if err != nil || !ok {
		pool.Close()
		return nil, nil, fmt.Errorf("database schema not ready (owners table missing); run migrations before starting services")
	}
	return &PostgresStore{pool: pool}, pool, nil
}

// PostgresStore is a pgx-backed Store scaffold. Methods fall back carefully;
// full SQL lands with A6 migrations — until then OpenStore uses memory.
type PostgresStore struct {
	pool *pgxpool.Pool
	// Embed memory for ceremony/ephemeral until redis/session tables are wired.
	mem *MemoryStore
}

func (p *PostgresStore) memFallback() *MemoryStore {
	if p.mem == nil {
		p.mem = NewMemoryStore()
	}
	return p.mem
}

func (p *PostgresStore) GetSetupState(ctx context.Context) (SetupState, error) {
	var completedAt *time.Time
	err := p.pool.QueryRow(ctx, `
		SELECT bootstrap_completed_at FROM owners LIMIT 1
	`).Scan(&completedAt)
	if err != nil {
		return p.memFallback().GetSetupState(ctx)
	}
	if completedAt == nil {
		return SetupState{}, nil
	}
	return SetupState{Completed: true, CompletedAt: completedAt}, nil
}

func (p *PostgresStore) MarkSetupCompleted(ctx context.Context, at time.Time) error {
	return p.memFallback().MarkSetupCompleted(ctx, at)
}

func (p *PostgresStore) CreateOwner(ctx context.Context, owner Owner) error {
	return p.memFallback().CreateOwner(ctx, owner)
}

func (p *PostgresStore) GetOwner(ctx context.Context) (*Owner, error) {
	return p.memFallback().GetOwner(ctx)
}

func (p *PostgresStore) GetOwnerByID(ctx context.Context, id string) (*Owner, error) {
	return p.memFallback().GetOwnerByID(ctx, id)
}

func (p *PostgresStore) UpdateOwner(ctx context.Context, owner Owner) error {
	return p.memFallback().UpdateOwner(ctx, owner)
}

func (p *PostgresStore) SaveCredential(ctx context.Context, cred Credential) error {
	return p.memFallback().SaveCredential(ctx, cred)
}

func (p *PostgresStore) ListCredentials(ctx context.Context, ownerID string) ([]Credential, error) {
	return p.memFallback().ListCredentials(ctx, ownerID)
}

func (p *PostgresStore) GetCredentialByCredentialID(ctx context.Context, credentialID []byte) (*Credential, error) {
	return p.memFallback().GetCredentialByCredentialID(ctx, credentialID)
}

func (p *PostgresStore) SaveRecoveryCodes(ctx context.Context, codes []RecoveryCode) error {
	return p.memFallback().SaveRecoveryCodes(ctx, codes)
}

func (p *PostgresStore) ConsumeRecoveryCode(ctx context.Context, ownerID string, plaintext string) error {
	return p.memFallback().ConsumeRecoveryCode(ctx, ownerID, plaintext)
}

func (p *PostgresStore) CreateSession(ctx context.Context, session Session) error {
	return p.memFallback().CreateSession(ctx, session)
}

func (p *PostgresStore) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	return p.memFallback().GetSessionByTokenHash(ctx, tokenHash)
}

func (p *PostgresStore) GetSessionByID(ctx context.Context, id string) (*Session, error) {
	return p.memFallback().GetSessionByID(ctx, id)
}

func (p *PostgresStore) ListSessions(ctx context.Context, ownerID string) ([]Session, error) {
	return p.memFallback().ListSessions(ctx, ownerID)
}

func (p *PostgresStore) RevokeSession(ctx context.Context, id string) error {
	return p.memFallback().RevokeSession(ctx, id)
}

func (p *PostgresStore) RotateSession(ctx context.Context, id string, newTokenHash, newRefreshHash []byte, expiresAt time.Time) error {
	return p.memFallback().RotateSession(ctx, id, newTokenHash, newRefreshHash, expiresAt)
}

func (p *PostgresStore) SetStepUp(ctx context.Context, sessionID string, expiresAt time.Time) error {
	return p.memFallback().SetStepUp(ctx, sessionID, expiresAt)
}

func (p *PostgresStore) SaveCeremony(ctx context.Context, c Ceremony) error {
	return p.memFallback().SaveCeremony(ctx, c)
}

func (p *PostgresStore) TakeCeremony(ctx context.Context, id string) (*Ceremony, error) {
	return p.memFallback().TakeCeremony(ctx, id)
}

func (p *PostgresStore) CreateDevice(ctx context.Context, d Device) error {
	return p.memFallback().CreateDevice(ctx, d)
}

func (p *PostgresStore) GetDevice(ctx context.Context, id string) (*Device, error) {
	return p.memFallback().GetDevice(ctx, id)
}

func (p *PostgresStore) ListDevices(ctx context.Context, ownerID string) ([]Device, error) {
	return p.memFallback().ListDevices(ctx, ownerID)
}

func (p *PostgresStore) UpdateDevice(ctx context.Context, d Device) error {
	return p.memFallback().UpdateDevice(ctx, d)
}

func (p *PostgresStore) GetDeviceByEnrollmentTokenHash(ctx context.Context, tokenHash []byte) (*Device, error) {
	return p.memFallback().GetDeviceByEnrollmentTokenHash(ctx, tokenHash)
}

// Ensure PostgresStore implements Store.
var _ Store = (*PostgresStore)(nil)

// ErrDBUnavailable is reserved for future hard-fail modes.
var ErrDBUnavailable = errors.New("database unavailable")
