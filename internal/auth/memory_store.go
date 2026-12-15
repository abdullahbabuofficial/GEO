package auth

import (
	"context"
	"crypto/subtle"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// MemoryStore is a concurrency-safe in-memory Store for tests and local fallback.
type MemoryStore struct {
	mu            sync.RWMutex
	setup         SetupState
	owner         *Owner
	credentials   map[string]Credential // by credential uuid
	credByBytes   map[string]string     // hex(credentialID) -> uuid
	recovery      []RecoveryCode
	sessions      map[string]Session // by session id
	sessByHash    map[string]string  // hex(tokenHash) -> session id
	ceremonies    map[string]Ceremony
	ceremonyRates map[string]*ceremonyRate
	devices       map[string]Device
	enrollByHash  map[string]string // hex(enrollment hash) -> device id
}

// NewMemoryStore constructs an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		credentials:   make(map[string]Credential),
		credByBytes:   make(map[string]string),
		sessions:      make(map[string]Session),
		sessByHash:    make(map[string]string),
		ceremonies:    make(map[string]Ceremony),
		ceremonyRates: make(map[string]*ceremonyRate),
		devices:       make(map[string]Device),
		enrollByHash:  make(map[string]string),
	}
}

func keyBytes(b []byte) string { return string(b) }

func (m *MemoryStore) GetSetupState(ctx context.Context) (SetupState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.setup, nil
}

func (m *MemoryStore) MarkSetupCompleted(ctx context.Context, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.setup.Completed {
		return ErrAlreadySetup
	}
	t := at
	m.setup = SetupState{Completed: true, CompletedAt: &t}
	return nil
}

func (m *MemoryStore) CreateOwner(ctx context.Context, owner Owner) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owner != nil {
		return ErrAlreadySetup
	}
	cp := owner
	m.owner = &cp
	return nil
}

func cloneOwner(o Owner) Owner {
	cp := o
	if o.Settings != nil {
		cp.Settings = make(map[string]any, len(o.Settings))
		for k, v := range o.Settings {
			cp.Settings[k] = v
		}
	}
	return cp
}

func (m *MemoryStore) GetOwner(ctx context.Context) (*Owner, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.owner == nil {
		return nil, ErrNotFound
	}
	cp := cloneOwner(*m.owner)
	return &cp, nil
}

func (m *MemoryStore) GetOwnerByID(ctx context.Context, id string) (*Owner, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.owner == nil || m.owner.ID != id {
		return nil, ErrNotFound
	}
	cp := cloneOwner(*m.owner)
	return &cp, nil
}

func (m *MemoryStore) UpdateOwner(ctx context.Context, owner Owner) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owner == nil || m.owner.ID != owner.ID {
		return ErrNotFound
	}
	cp := cloneOwner(owner)
	m.owner = &cp
	return nil
}

func (m *MemoryStore) SaveCredential(ctx context.Context, cred Credential) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev, ok := m.credentials[cred.ID]; ok {
		// Non-zero counters must move forward. Zero staying zero is a valid
		// authenticator that does not implement a signature counter.
		if cred.SignCount < prev.SignCount || (cred.SignCount == prev.SignCount && cred.SignCount != 0) {
			return ErrUnauthorized
		}
	}
	m.credentials[cred.ID] = cred
	m.credByBytes[keyBytes(cred.CredentialID)] = cred.ID
	return nil
}

func (m *MemoryStore) ListCredentials(ctx context.Context, ownerID string) ([]Credential, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Credential, 0)
	for _, c := range m.credentials {
		if c.OwnerID == ownerID && c.RevokedAt == nil {
			out = append(out, c)
		}
	}
	return out, nil
}

func (m *MemoryStore) GetCredentialByCredentialID(ctx context.Context, credentialID []byte) (*Credential, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.credByBytes[keyBytes(credentialID)]
	if !ok {
		return nil, ErrNotFound
	}
	c := m.credentials[id]
	return &c, nil
}

func (m *MemoryStore) SaveRecoveryCodes(ctx context.Context, codes []RecoveryCode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recovery = append(m.recovery, codes...)
	return nil
}

func (m *MemoryStore) ConsumeRecoveryCode(ctx context.Context, ownerID string, plaintext string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.recovery {
		rc := &m.recovery[i]
		if rc.OwnerID != ownerID || rc.UsedAt != nil {
			continue
		}
		if bcrypt.CompareHashAndPassword(rc.CodeHash, []byte(plaintext)) != nil {
			continue
		}
		now := time.Now().UTC()
		rc.UsedAt = &now
		return nil
	}
	return ErrInvalidRecovery
}

func (m *MemoryStore) CreateSession(ctx context.Context, session Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[session.ID] = session
	m.sessByHash[keyBytes(session.TokenHash)] = session.ID
	return nil
}

func (m *MemoryStore) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.sessByHash[keyBytes(tokenHash)]
	if !ok {
		return nil, ErrNotFound
	}
	s := m.sessions[id]
	return &s, nil
}

func (m *MemoryStore) GetSessionByID(ctx context.Context, id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &s, nil
}

func (m *MemoryStore) ListSessions(ctx context.Context, ownerID string) ([]Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Session, 0)
	for _, s := range m.sessions {
		if s.OwnerID == ownerID && s.RevokedAt == nil {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *MemoryStore) RevokeSession(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return ErrNotFound
	}
	now := time.Now().UTC()
	s.RevokedAt = &now
	m.sessions[id] = s
	return nil
}

func (m *MemoryStore) RotateSession(ctx context.Context, id string, newTokenHash, newRefreshHash []byte, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return ErrNotFound
	}
	delete(m.sessByHash, keyBytes(s.TokenHash))
	s.TokenHash = newTokenHash
	s.RefreshTokenHash = newRefreshHash
	s.ExpiresAt = expiresAt
	m.sessions[id] = s
	m.sessByHash[keyBytes(newTokenHash)] = id
	return nil
}

func (m *MemoryStore) SetStepUp(ctx context.Context, sessionID string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	s.StepUpExpiresAt = &expiresAt
	m.sessions[sessionID] = s
	return nil
}

const (
	// Anonymous login and bootstrap share one budget. Step-up and registration
	// share another, so an anonymous flood cannot consume them.
	maxAnonymousCeremonies     = 48
	maxAuthenticatedCeremonies = 16
	// maxOutstandingCeremonies is the memory backstop across both budgets.
	maxOutstandingCeremonies     = maxAnonymousCeremonies + maxAuthenticatedCeremonies
	anonymousCeremoniesPerIP     = 8
	authenticatedCeremoniesPerIP = 30
	ceremonyRateWindow           = time.Minute
	// maxCeremonyRateKeys bounds the per-IP limiter. A rejected address is not
	// inserted. When the map is full, the quietest address is forgotten so a
	// rotating source cannot grow it without limit.
	maxCeremonyRateKeys = 128
)

type ceremonyRate struct {
	anonymous     []time.Time
	authenticated []time.Time
}

func (m *MemoryStore) pruneCeremoniesLocked(now time.Time) {
	for id, c := range m.ceremonies {
		if !now.Before(c.ExpiresAt) {
			delete(m.ceremonies, id)
		}
	}
}

func pruneRate(stamps []time.Time, now time.Time) []time.Time {
	out := stamps[:0]
	for _, ts := range stamps {
		if now.Sub(ts) < ceremonyRateWindow {
			out = append(out, ts)
		}
	}
	return out
}

func (m *MemoryStore) pruneRatesLocked(now time.Time) {
	for ip, rate := range m.ceremonyRates {
		rate.anonymous = pruneRate(rate.anonymous, now)
		rate.authenticated = pruneRate(rate.authenticated, now)
		if len(rate.anonymous) == 0 && len(rate.authenticated) == 0 {
			delete(m.ceremonyRates, ip)
		}
	}
}

func latestRateStamp(rate *ceremonyRate) time.Time {
	var latest time.Time
	for _, ts := range rate.anonymous {
		if ts.After(latest) {
			latest = ts
		}
	}
	for _, ts := range rate.authenticated {
		if ts.After(latest) {
			latest = ts
		}
	}
	return latest
}

func (m *MemoryStore) evictOldestRateLocked() {
	var oldestIP string
	var oldest time.Time
	for ip, rate := range m.ceremonyRates {
		ts := latestRateStamp(rate)
		if oldestIP == "" || ts.Before(oldest) {
			oldestIP = ip
			oldest = ts
		}
	}
	if oldestIP != "" {
		delete(m.ceremonyRates, oldestIP)
	}
}

func (m *MemoryStore) noteCeremonyRateLocked(ip string, authenticated bool, now time.Time) {
	rate := m.ceremonyRates[ip]
	if rate == nil {
		if len(m.ceremonyRates) >= maxCeremonyRateKeys {
			m.evictOldestRateLocked()
		}
		rate = &ceremonyRate{}
		m.ceremonyRates[ip] = rate
	}
	if authenticated {
		rate.authenticated = append(rate.authenticated, now)
		return
	}
	rate.anonymous = append(rate.anonymous, now)
}

func (m *MemoryStore) countCeremonyClassesLocked() (anonymous, authenticated int) {
	for _, c := range m.ceremonies {
		if c.Authenticated {
			authenticated++
			continue
		}
		anonymous++
	}
	return anonymous, authenticated
}

func (m *MemoryStore) SaveCeremony(ctx context.Context, c Ceremony) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	m.pruneCeremoniesLocked(now)
	m.pruneRatesLocked(now)
	if _, replacing := m.ceremonies[c.ID]; replacing {
		m.ceremonies[c.ID] = c
		return nil
	}
	authn := c.Authenticated
	if c.ClientIP != "" {
		if rate := m.ceremonyRates[c.ClientIP]; rate != nil {
			if authn && len(rate.authenticated) >= authenticatedCeremoniesPerIP {
				return ErrTooManyCeremonies
			}
			if !authn && len(rate.anonymous) >= anonymousCeremoniesPerIP {
				return ErrTooManyCeremonies
			}
		}
	}
	anonN, authN := m.countCeremonyClassesLocked()
	switch {
	case authn && authN >= maxAuthenticatedCeremonies:
		return ErrTooManyCeremonies
	case !authn && anonN >= maxAnonymousCeremonies:
		return ErrTooManyCeremonies
	case len(m.ceremonies) >= maxOutstandingCeremonies:
		return ErrTooManyCeremonies
	}
	if c.ClientIP != "" {
		m.noteCeremonyRateLocked(c.ClientIP, authn, now)
	}
	m.ceremonies[c.ID] = c
	return nil
}

func (m *MemoryStore) TakeCeremony(ctx context.Context, id string) (*Ceremony, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	m.pruneCeremoniesLocked(now)
	c, ok := m.ceremonies[id]
	if !ok {
		return nil, ErrCeremonyExpired
	}
	delete(m.ceremonies, id)
	return &c, nil
}

func (m *MemoryStore) CreateDevice(ctx context.Context, d Device) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices[d.ID] = d
	if len(d.EnrollmentSecretHash) > 0 {
		m.enrollByHash[keyBytes(d.EnrollmentSecretHash)] = d.ID
	}
	return nil
}

func (m *MemoryStore) GetDevice(ctx context.Context, id string) (*Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.devices[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &d, nil
}

func (m *MemoryStore) ListDevices(ctx context.Context, ownerID string) ([]Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Device, 0)
	for _, d := range m.devices {
		if d.OwnerID == ownerID {
			out = append(out, d)
		}
	}
	return out, nil
}

func (m *MemoryStore) UpdateDevice(ctx context.Context, d Device) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.devices[d.ID]; !ok {
		return ErrNotFound
	}
	m.devices[d.ID] = d
	if len(d.EnrollmentSecretHash) > 0 {
		m.enrollByHash[keyBytes(d.EnrollmentSecretHash)] = d.ID
	}
	return nil
}

func (m *MemoryStore) GetDeviceByEnrollmentTokenHash(ctx context.Context, tokenHash []byte) (*Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.enrollByHash[keyBytes(tokenHash)]
	if !ok {
		// constant-time-ish scan fallback
		for _, d := range m.devices {
			if subtle.ConstantTimeCompare(d.EnrollmentSecretHash, tokenHash) == 1 {
				cp := d
				return &cp, nil
			}
		}
		return nil, ErrNotFound
	}
	d := m.devices[id]
	return &d, nil
}
