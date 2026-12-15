package auth

import (
	"context"
	"crypto/subtle"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// MemoryStore is a concurrency-safe in-memory Store for unit tests and local memory mode.
type MemoryStore struct {
	mu          sync.RWMutex
	setup       SetupState
	owner       *Owner
	credentials map[string]Credential // by credential uuid
	credByBytes map[string]string     // raw credentialID bytes -> uuid
	recovery    []RecoveryCode
	sessions    map[string]Session // by session id
	sessByHash  map[string]string  // raw tokenHash bytes -> session id
	ceremonies  map[string]Ceremony
	// ceremonyRates is the per-IP admission window. Rejected addresses are not inserted.
	ceremonyRates map[string]*ceremonyRate
	devices       map[string]Device
	enrollByHash  map[string]string // raw enrollment hash -> device id
	consents      map[string]map[string]Consent
	auditEvents   map[string][]AuditEvent
	nextAuditID   int64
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
		consents:      make(map[string]map[string]Consent),
		auditEvents:   make(map[string][]AuditEvent),
	}
}

func keyBytes(b []byte) string { return string(b) }

func cloneBytes(b []byte) []byte {
	if b == nil {
		return nil
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	return cp
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	cp := *t
	return &cp
}

func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	cp := make(map[string]any, len(m))
	for k, v := range m {
		cp[k] = v
	}
	return cp
}

func cloneOwner(o Owner) Owner {
	cp := o
	cp.BootstrapCompletedAt = cloneTimePtr(o.BootstrapCompletedAt)
	cp.Settings = cloneMap(o.Settings)
	return cp
}

func cloneCredential(c Credential) Credential {
	cp := c
	cp.CredentialID = cloneBytes(c.CredentialID)
	cp.PublicKey = cloneBytes(c.PublicKey)
	cp.AAGUID = cloneBytes(c.AAGUID)
	cp.LastUsedAt = cloneTimePtr(c.LastUsedAt)
	cp.RevokedAt = cloneTimePtr(c.RevokedAt)
	return cp
}

func cloneSession(s Session) Session {
	cp := s
	cp.TokenHash = cloneBytes(s.TokenHash)
	cp.IPHash = cloneBytes(s.IPHash)
	cp.UserAgentHash = cloneBytes(s.UserAgentHash)
	cp.RefreshTokenHash = cloneBytes(s.RefreshTokenHash)
	cp.RevokedAt = cloneTimePtr(s.RevokedAt)
	cp.StepUpExpiresAt = cloneTimePtr(s.StepUpExpiresAt)
	return cp
}

func cloneCeremony(c Ceremony) Ceremony {
	cp := c
	cp.Challenge = cloneBytes(c.Challenge)
	cp.SessionData = cloneBytes(c.SessionData)
	return cp
}

func cloneDevice(d Device) Device {
	cp := d
	cp.DevicePublicKey = cloneBytes(d.DevicePublicKey)
	cp.DeviceTokenHash = cloneBytes(d.DeviceTokenHash)
	cp.IngestSecret = cloneBytes(d.IngestSecret)
	cp.EnrollmentSecretHash = cloneBytes(d.EnrollmentSecretHash)
	cp.EnrollmentTokenExp = cloneTimePtr(d.EnrollmentTokenExp)
	cp.LastSeenAt = cloneTimePtr(d.LastSeenAt)
	cp.RevokedAt = cloneTimePtr(d.RevokedAt)
	return cp
}

func cloneConsent(c Consent) Consent {
	cp := c
	cp.GrantedAt = cloneTimePtr(c.GrantedAt)
	cp.RevokedAt = cloneTimePtr(c.RevokedAt)
	return cp
}

func cloneAuditEvent(e AuditEvent) AuditEvent {
	cp := e
	cp.Metadata = cloneMap(e.Metadata)
	cp.PrevHash = cloneBytes(e.PrevHash)
	cp.Hash = cloneBytes(e.Hash)
	return cp
}

func (m *MemoryStore) GetSetupState(ctx context.Context) (SetupState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return SetupState{
		Completed:   m.setup.Completed,
		CompletedAt: cloneTimePtr(m.setup.CompletedAt),
	}, nil
}

func (m *MemoryStore) MarkSetupCompleted(ctx context.Context, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.setup.Completed {
		return ErrAlreadySetup
	}
	t := at.UTC()
	m.setup = SetupState{Completed: true, CompletedAt: &t}
	if m.owner != nil {
		m.owner.BootstrapCompletedAt = &t
	}
	return nil
}

func (m *MemoryStore) CreateOwner(ctx context.Context, owner Owner) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owner != nil {
		return ErrAlreadySetup
	}
	cp := cloneOwner(owner)
	m.owner = &cp
	return nil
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
	cp := cloneCredential(cred)
	if prev, ok := m.credByBytes[keyBytes(cp.CredentialID)]; ok && prev != cp.ID {
		return ErrConflict
	}
	m.credentials[cp.ID] = cp
	m.credByBytes[keyBytes(cp.CredentialID)] = cp.ID
	return nil
}

func (m *MemoryStore) ListCredentials(ctx context.Context, ownerID string) ([]Credential, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Credential, 0)
	for _, c := range m.credentials {
		if c.OwnerID == ownerID && c.RevokedAt == nil {
			out = append(out, cloneCredential(c))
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
	c := cloneCredential(m.credentials[id])
	return &c, nil
}

func (m *MemoryStore) UpdateCredentialSignCount(ctx context.Context, ownerID string, credentialID []byte, signCount uint32, usedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.credByBytes[keyBytes(credentialID)]
	if !ok {
		return ErrNotFound
	}
	c, ok := m.credentials[id]
	if !ok || c.OwnerID != ownerID || c.RevokedAt != nil {
		return ErrNotFound
	}
	// Compare-and-set under the store lock. A non-zero counter must increase.
	// A counter that stays zero is a real authenticator value, not a regression.
	if !(c.SignCount < signCount || (c.SignCount == 0 && signCount == 0)) {
		return ErrUnauthorized
	}
	t := usedAt.UTC()
	c.SignCount = signCount
	c.LastUsedAt = &t
	m.credentials[id] = c
	return nil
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
	now := time.Now().UTC()
	for i := range m.recovery {
		rc := &m.recovery[i]
		if rc.OwnerID != ownerID || rc.UsedAt != nil {
			continue
		}
		if rc.ExpiresAt != nil && now.After(*rc.ExpiresAt) {
			continue
		}
		if bcrypt.CompareHashAndPassword(rc.CodeHash, []byte(plaintext)) != nil {
			continue
		}
		t := now
		rc.UsedAt = &t
		return nil
	}
	return ErrInvalidRecovery
}

func (m *MemoryStore) CreateSession(ctx context.Context, session Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := cloneSession(session)
	m.sessions[cp.ID] = cp
	m.sessByHash[keyBytes(cp.TokenHash)] = cp.ID
	return nil
}

func (m *MemoryStore) GetSessionByTokenHash(ctx context.Context, tokenHash []byte) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.sessByHash[keyBytes(tokenHash)]
	if !ok {
		return nil, ErrNotFound
	}
	s := cloneSession(m.sessions[id])
	return &s, nil
}

func (m *MemoryStore) GetSessionByID(ctx context.Context, id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := cloneSession(s)
	return &cp, nil
}

func (m *MemoryStore) ListSessions(ctx context.Context, ownerID string) ([]Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Session, 0)
	for _, s := range m.sessions {
		if s.OwnerID == ownerID && s.RevokedAt == nil {
			out = append(out, cloneSession(s))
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
	s.TokenHash = cloneBytes(newTokenHash)
	s.RefreshTokenHash = cloneBytes(newRefreshHash)
	s.ExpiresAt = expiresAt
	m.sessions[id] = s
	m.sessByHash[keyBytes(s.TokenHash)] = id
	return nil
}

func (m *MemoryStore) SetStepUp(ctx context.Context, sessionID string, expiresAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	t := expiresAt.UTC()
	s.StepUpExpiresAt = &t
	m.sessions[sessionID] = s
	return nil
}

func (m *MemoryStore) ClearStepUp(ctx context.Context, sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[sessionID]
	if !ok {
		return ErrNotFound
	}
	s.StepUpExpiresAt = nil
	m.sessions[sessionID] = s
	return nil
}

func (m *MemoryStore) SaveCeremony(ctx context.Context, c Ceremony) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ceremonyRates == nil {
		m.ceremonyRates = make(map[string]*ceremonyRate)
	}
	return gateCeremony(m.ceremonyRates, m.ceremonies, cloneCeremony(c), time.Now().UTC())
}

func (m *MemoryStore) TakeCeremony(ctx context.Context, id string) (*Ceremony, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.ceremonies[id]
	if !ok {
		return nil, ErrCeremonyExpired
	}
	delete(m.ceremonies, id)
	if time.Now().UTC().After(c.ExpiresAt) {
		return nil, ErrCeremonyExpired
	}
	cp := cloneCeremony(c)
	return &cp, nil
}

func (m *MemoryStore) CreateDevice(ctx context.Context, d Device) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := cloneDevice(d)
	m.devices[cp.ID] = cp
	if len(cp.EnrollmentSecretHash) > 0 {
		m.enrollByHash[keyBytes(cp.EnrollmentSecretHash)] = cp.ID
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
	cp := cloneDevice(d)
	return &cp, nil
}

func (m *MemoryStore) ListDevices(ctx context.Context, ownerID string) ([]Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Device, 0)
	for _, d := range m.devices {
		if d.OwnerID == ownerID {
			out = append(out, cloneDevice(d))
		}
	}
	return out, nil
}

func (m *MemoryStore) UpdateDevice(ctx context.Context, d Device) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	old, ok := m.devices[d.ID]
	if !ok {
		return ErrNotFound
	}
	if len(old.EnrollmentSecretHash) > 0 {
		delete(m.enrollByHash, keyBytes(old.EnrollmentSecretHash))
	}
	cp := cloneDevice(d)
	m.devices[cp.ID] = cp
	if len(cp.EnrollmentSecretHash) > 0 {
		m.enrollByHash[keyBytes(cp.EnrollmentSecretHash)] = cp.ID
	}
	return nil
}

func (m *MemoryStore) GetDeviceByEnrollmentTokenHash(ctx context.Context, tokenHash []byte) (*Device, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.enrollByHash[keyBytes(tokenHash)]
	if !ok {
		for _, d := range m.devices {
			if len(d.EnrollmentSecretHash) > 0 && subtle.ConstantTimeCompare(d.EnrollmentSecretHash, tokenHash) == 1 {
				cp := cloneDevice(d)
				return &cp, nil
			}
		}
		return nil, ErrNotFound
	}
	d := cloneDevice(m.devices[id])
	return &d, nil
}

func (m *MemoryStore) UpsertConsent(ctx context.Context, c Consent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	byPurpose, ok := m.consents[c.OwnerID]
	if !ok {
		byPurpose = make(map[string]Consent)
		m.consents[c.OwnerID] = byPurpose
	}
	now := time.Now().UTC()
	cp := cloneConsent(c)
	if cp.Version == "" {
		cp.Version = "1"
	}
	if existing, exists := byPurpose[cp.Purpose]; exists {
		if cp.ID == "" {
			cp.ID = existing.ID
		}
		if cp.CreatedAt.IsZero() {
			cp.CreatedAt = existing.CreatedAt
		}
		if !cp.Granted && cp.GrantedAt == nil {
			cp.GrantedAt = cloneTimePtr(existing.GrantedAt)
		}
	} else {
		if cp.ID == "" {
			cp.ID = uuid.NewString()
		}
		if cp.CreatedAt.IsZero() {
			cp.CreatedAt = now
		}
	}
	if cp.Granted {
		if cp.GrantedAt == nil {
			t := now
			cp.GrantedAt = &t
		}
		cp.RevokedAt = nil
	} else {
		if cp.RevokedAt == nil {
			t := now
			cp.RevokedAt = &t
		}
	}
	cp.UpdatedAt = now
	byPurpose[cp.Purpose] = cp
	return nil
}

func (m *MemoryStore) GetConsent(ctx context.Context, ownerID, purpose string) (*Consent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	byPurpose, ok := m.consents[ownerID]
	if !ok {
		return nil, ErrNotFound
	}
	c, ok := byPurpose[purpose]
	if !ok {
		return nil, ErrNotFound
	}
	cp := cloneConsent(c)
	return &cp, nil
}

func (m *MemoryStore) ListConsents(ctx context.Context, ownerID string) ([]Consent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	byPurpose := m.consents[ownerID]
	out := make([]Consent, 0, len(byPurpose))
	for _, c := range byPurpose {
		out = append(out, cloneConsent(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Purpose < out[j].Purpose })
	return out, nil
}

func (m *MemoryStore) RevokeConsent(ctx context.Context, ownerID, purpose string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	byPurpose, ok := m.consents[ownerID]
	if !ok {
		return ErrNotFound
	}
	c, ok := byPurpose[purpose]
	if !ok {
		return ErrNotFound
	}
	now := time.Now().UTC()
	c.Granted = false
	c.RevokedAt = &now
	c.UpdatedAt = now
	byPurpose[purpose] = c
	return nil
}

func (m *MemoryStore) IsConsentGranted(ctx context.Context, ownerID, purpose string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	byPurpose, ok := m.consents[ownerID]
	if !ok {
		return false, nil
	}
	c, ok := byPurpose[purpose]
	if !ok {
		return false, nil
	}
	return c.Granted && c.RevokedAt == nil, nil
}

func (m *MemoryStore) AppendAuditEvent(ctx context.Context, evt AuditEvent) (*AuditEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextAuditID++
	cp := cloneAuditEvent(evt)
	cp.ID = m.nextAuditID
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

	existing := m.auditEvents[cp.OwnerID]
	if len(existing) > 0 {
		cp.PrevHash = cloneBytes(existing[len(existing)-1].Hash)
	} else {
		cp.PrevHash = nil
	}
	cp.Hash = ComputeAuditEventHash(cp.PrevHash, cp)
	m.auditEvents[cp.OwnerID] = append(existing, cp)

	out := cloneAuditEvent(cp)
	return &out, nil
}

func (m *MemoryStore) ListAuditEvents(ctx context.Context, ownerID string, limit int) ([]AuditEvent, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	all := m.auditEvents[ownerID]
	valid := VerifyAuditChain(all, true)

	n := len(all)
	count := n
	if limit > 0 && limit < count {
		count = limit
	}
	out := make([]AuditEvent, 0, count)
	for i := n - 1; i >= n-count; i-- {
		out = append(out, cloneAuditEvent(all[i]))
	}
	return out, valid, nil
}

// ListAuditEventsPage returns newest-first audit events with ID < beforeID (when beforeID > 0),
// a nextCursor ID when more older rows exist, and chain verification status.
func (m *MemoryStore) ListAuditEventsPage(ctx context.Context, ownerID string, limit int, beforeID int64) ([]AuditEvent, int64, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	all := m.auditEvents[ownerID]

	end := len(all)
	if beforeID > 0 {
		for end > 0 && all[end-1].ID >= beforeID {
			end--
		}
	}
	start := 0
	hasMore := false
	if limit > 0 && end > limit+1 {
		start = end - (limit + 1)
		hasMore = true
	} else if limit > 0 && end > limit {
		hasMore = true
	}

	windowAsc := all[start:end]
	valid := VerifyAuditChain(windowAsc, start == 0)

	count := end
	if limit > 0 && limit < count {
		count = limit
	}
	out := make([]AuditEvent, 0, count)
	for i := end - 1; i >= end-count; i-- {
		out = append(out, cloneAuditEvent(all[i]))
	}
	var nextCursor int64
	if hasMore && len(out) > 0 {
		nextCursor = out[len(out)-1].ID
	}
	return out, nextCursor, valid, nil
}

// Ensure MemoryStore implements Store.
var _ Store = (*MemoryStore)(nil)
