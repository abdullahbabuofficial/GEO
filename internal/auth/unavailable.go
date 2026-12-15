package auth

import (
	"context"
	"errors"
	"time"
)

// UnavailableStore fails every call. It is used when DATABASE_URL is set and
// Postgres cannot be used. It is not a memory store.
type UnavailableStore struct {
	err error
}

// NewUnavailableStore returns a Store whose methods return err.
// err is wrapped so errors.Is(err, ErrDBUnavailable) is true.
func NewUnavailableStore(err error) *UnavailableStore {
	if err == nil || !errors.Is(err, ErrDBUnavailable) {
		if err == nil {
			err = ErrDBUnavailable
		} else {
			err = errors.Join(ErrDBUnavailable, err)
		}
	}
	return &UnavailableStore{err: err}
}

func (u *UnavailableStore) GetSetupState(context.Context) (SetupState, error) {
	return SetupState{}, u.err
}
func (u *UnavailableStore) MarkSetupCompleted(context.Context, time.Time) error { return u.err }
func (u *UnavailableStore) CreateOwner(context.Context, Owner) error            { return u.err }
func (u *UnavailableStore) GetOwner(context.Context) (*Owner, error) {
	return nil, u.err
}
func (u *UnavailableStore) GetOwnerByID(context.Context, string) (*Owner, error) {
	return nil, u.err
}
func (u *UnavailableStore) UpdateOwner(context.Context, Owner) error { return u.err }
func (u *UnavailableStore) SaveCredential(context.Context, Credential) error {
	return u.err
}
func (u *UnavailableStore) ListCredentials(context.Context, string) ([]Credential, error) {
	return nil, u.err
}
func (u *UnavailableStore) GetCredentialByCredentialID(context.Context, []byte) (*Credential, error) {
	return nil, u.err
}
func (u *UnavailableStore) SaveRecoveryCodes(context.Context, []RecoveryCode) error {
	return u.err
}
func (u *UnavailableStore) ConsumeRecoveryCode(context.Context, string, string) error {
	return u.err
}
func (u *UnavailableStore) CreateSession(context.Context, Session) error { return u.err }
func (u *UnavailableStore) GetSessionByTokenHash(context.Context, []byte) (*Session, error) {
	return nil, u.err
}
func (u *UnavailableStore) GetSessionByID(context.Context, string) (*Session, error) {
	return nil, u.err
}
func (u *UnavailableStore) ListSessions(context.Context, string) ([]Session, error) {
	return nil, u.err
}
func (u *UnavailableStore) RevokeSession(context.Context, string) error { return u.err }
func (u *UnavailableStore) RotateSession(context.Context, string, []byte, []byte, time.Time) error {
	return u.err
}
func (u *UnavailableStore) SetStepUp(context.Context, string, time.Time) error { return u.err }
func (u *UnavailableStore) SaveCeremony(context.Context, Ceremony) error       { return u.err }
func (u *UnavailableStore) TakeCeremony(context.Context, string) (*Ceremony, error) {
	return nil, u.err
}
func (u *UnavailableStore) CreateDevice(context.Context, Device) error { return u.err }
func (u *UnavailableStore) GetDevice(context.Context, string) (*Device, error) {
	return nil, u.err
}
func (u *UnavailableStore) ListDevices(context.Context, string) ([]Device, error) {
	return nil, u.err
}
func (u *UnavailableStore) UpdateDevice(context.Context, Device) error { return u.err }
func (u *UnavailableStore) GetDeviceByEnrollmentTokenHash(context.Context, []byte) (*Device, error) {
	return nil, u.err
}

var _ Store = (*UnavailableStore)(nil)
