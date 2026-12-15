package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// SessionInfo is a safe view of a session for API responses.
type SessionInfo struct {
	ID              string     `json:"id"`
	CreatedAt       time.Time  `json:"created_at"`
	ExpiresAt       time.Time  `json:"expires_at"`
	StepUpActive    bool       `json:"step_up_active"`
	StepUpExpiresAt *time.Time `json:"step_up_expires_at,omitempty"`
	Current         bool       `json:"current,omitempty"`
}

// ResolveSession validates a raw session cookie value.
func (s *Service) ResolveSession(ctx context.Context, rawToken string) (*Session, error) {
	if rawToken == "" {
		return nil, ErrUnauthorized
	}
	hash := HashToken(rawToken)
	sess, err := s.Store.GetSessionByTokenHash(ctx, hash)
	if err != nil {
		return nil, lookupAuthErr(err)
	}
	if sess.RevokedAt != nil {
		return nil, ErrUnauthorized
	}
	if time.Now().UTC().After(sess.ExpiresAt) {
		return nil, ErrSessionExpired
	}
	return sess, nil
}

func isDatabaseFailure(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "08000", "08001", "08003", "08004", "08006", "08007", "53300", "57P01", "57P02", "57P03", "57P05":
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	for _, part := range []string{"connection refused", "connection reset", "broken pipe", "conn closed", "closed pool"} {
		if strings.Contains(msg, part) {
			return true
		}
	}
	return false
}

// AsUnavailable returns ErrDBUnavailable when err is a database outage.
// Every other error is returned unchanged.
func AsUnavailable(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrDBUnavailable) || isDatabaseFailure(err) {
		return fmt.Errorf("%w: %v", ErrDBUnavailable, err)
	}
	return err
}

// lookupAuthErr maps a missing row to 401 and a database failure to 503.
// Any other lookup error stays unauthorized so a store bug cannot mint a session.
func lookupAuthErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotFound) {
		return ErrUnauthorized
	}
	if errors.Is(err, ErrDBUnavailable) || isDatabaseFailure(err) {
		return ErrDBUnavailable
	}
	return ErrUnauthorized
}

// HasStepUp reports whether the session currently has admin step-up.
func HasStepUp(sess *Session) bool {
	if sess == nil || sess.StepUpExpiresAt == nil {
		return false
	}
	return time.Now().UTC().Before(*sess.StepUpExpiresAt)
}

// RequireStepUp returns ErrStepUpRequired when step-up is missing/expired.
func RequireStepUp(sess *Session) error {
	if !HasStepUp(sess) {
		return ErrStepUpRequired
	}
	return nil
}

// RotateRefresh conceptually rotates the session token and refresh hash.
func (s *Service) RotateRefresh(ctx context.Context, sessionID string) (newToken string, expiresAt time.Time, err error) {
	token, hash, err := NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	_, refreshHash, err := NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt = time.Now().UTC().Add(s.SessionTTL)
	if err := s.Store.RotateSession(ctx, sessionID, hash, refreshHash, expiresAt); err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

// ListSessions returns non-revoked sessions for an owner.
func (s *Service) ListSessions(ctx context.Context, ownerID string) ([]SessionInfo, error) {
	list, err := s.Store.ListSessions(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, 0, len(list))
	for _, sess := range list {
		info := SessionInfo{
			ID:              sess.ID,
			CreatedAt:       sess.CreatedAt,
			ExpiresAt:       sess.ExpiresAt,
			StepUpActive:    HasStepUp(&sess),
			StepUpExpiresAt: sess.StepUpExpiresAt,
		}
		out = append(out, info)
	}
	return out, nil
}

// RevokeSession revokes a session by id for the owner.
func (s *Service) RevokeSession(ctx context.Context, ownerID, sessionID string) error {
	sess, err := s.Store.GetSessionByID(ctx, sessionID)
	if err != nil {
		return err
	}
	if sess.OwnerID != ownerID {
		return ErrNotFound
	}
	return s.Store.RevokeSession(ctx, sessionID)
}

// ConsumeRecovery validates a recovery code and issues a short session for re-bind.
func (s *Service) ConsumeRecovery(ctx context.Context, code string) (*FinishLoginResult, error) {
	st, err := s.Store.GetSetupState(ctx)
	if err != nil {
		return nil, err
	}
	if !st.Completed {
		return nil, ErrSetupIncomplete
	}
	owner, err := s.Store.GetOwner(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Store.ConsumeRecoveryCode(ctx, owner.ID, code); err != nil {
		return nil, err
	}
	token, hash, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	_, refreshHash, err := NewSessionToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	expires := now.Add(s.SessionTTL)
	sessID := uuid.NewString()
	sess := Session{
		ID:               sessID,
		OwnerID:          owner.ID,
		TokenHash:        hash,
		CreatedAt:        now,
		ExpiresAt:        expires,
		RefreshTokenHash: refreshHash,
	}
	if err := s.Store.CreateSession(ctx, sess); err != nil {
		return nil, err
	}
	return &FinishLoginResult{
		SessionToken: token,
		SessionID:    sessID,
		ExpiresAt:    expires,
	}, nil
}
