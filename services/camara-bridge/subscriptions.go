package main

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// SubscriptionLifecycle scaffolds renew / cancel / expire / retry / quota
// monitoring for Geofencing Subscriptions 0.6.0 (CAMARA r4.3).
type SubscriptionLifecycle struct {
	log      *slog.Logger
	provider Provider

	mu    sync.Mutex
	meta  map[string]*subMeta
	quota QuotaMonitor
}

type subMeta struct {
	ID           string
	ExpireAt     *time.Time
	RetryCount   int
	LastError    string
	CancelQueued bool
	RenewQueued  bool
}

// QuotaMonitor tracks subscription quota usage (scaffold).
type QuotaMonitor struct {
	mu       sync.Mutex
	Limit    int
	Active   int
	WarnedAt time.Time
}

func NewSubscriptionLifecycle(log *slog.Logger, provider Provider, quotaLimit int) *SubscriptionLifecycle {
	if quotaLimit <= 0 {
		quotaLimit = 100
	}
	return &SubscriptionLifecycle{
		log:      log,
		provider: provider,
		meta:     make(map[string]*subMeta),
		quota:    QuotaMonitor{Limit: quotaLimit},
	}
}

func (m *SubscriptionLifecycle) Track(sub Subscription) {
	m.mu.Lock()
	m.meta[sub.ID] = &subMeta{ID: sub.ID, ExpireAt: sub.ExpiresAt}
	m.mu.Unlock()
	m.quota.mu.Lock()
	m.quota.Active++
	m.quota.mu.Unlock()
	m.checkQuota()
}

// Renew scaffolds a renewal call against the provider.
func (m *SubscriptionLifecycle) Renew(ctx context.Context, id string) error {
	m.mu.Lock()
	meta, ok := m.meta[id]
	if ok {
		meta.RenewQueued = true
	}
	m.mu.Unlock()
	m.log.Info("subscription renew scaffold", "subscription_id", id)
	// Future: call provider renew / recreate before ExpiresAt.
	_, err := m.provider.GetGeofenceSubscription(ctx, id)
	return err
}

// Cancel deletes the remote subscription (Geofencing Subscriptions 0.6.0 DELETE).
func (m *SubscriptionLifecycle) Cancel(ctx context.Context, id string) error {
	m.mu.Lock()
	if meta, ok := m.meta[id]; ok {
		meta.CancelQueued = true
	}
	m.mu.Unlock()
	err := m.provider.DeleteGeofenceSubscription(ctx, id)
	if err == nil {
		m.mu.Lock()
		delete(m.meta, id)
		m.mu.Unlock()
		m.quota.mu.Lock()
		if m.quota.Active > 0 {
			m.quota.Active--
		}
		m.quota.mu.Unlock()
	}
	return err
}

// Expire marks local state when a subscription passes ExpiresAt.
func (m *SubscriptionLifecycle) Expire(id string) {
	m.mu.Lock()
	delete(m.meta, id)
	m.mu.Unlock()
	m.quota.mu.Lock()
	if m.quota.Active > 0 {
		m.quota.Active--
	}
	m.quota.mu.Unlock()
	m.log.Info("subscription expired", "subscription_id", id)
}

// Retry records a delivery/API failure for later backoff (scaffold).
func (m *SubscriptionLifecycle) Retry(id string, cause error) {
	m.mu.Lock()
	meta, ok := m.meta[id]
	if !ok {
		meta = &subMeta{ID: id}
		m.meta[id] = meta
	}
	meta.RetryCount++
	if cause != nil {
		meta.LastError = cause.Error()
	}
	count := meta.RetryCount
	m.mu.Unlock()
	m.log.Warn("subscription retry scaffold", "subscription_id", id, "retry_count", count)
}

func (m *SubscriptionLifecycle) checkQuota() {
	m.quota.mu.Lock()
	defer m.quota.mu.Unlock()
	if m.quota.Limit <= 0 {
		return
	}
	if m.quota.Active >= m.quota.Limit*9/10 {
		if time.Since(m.quota.WarnedAt) > time.Minute {
			m.quota.WarnedAt = time.Now()
			m.log.Warn("subscription quota near limit",
				"active", m.quota.Active, "limit", m.quota.Limit)
		}
	}
}

func (m *SubscriptionLifecycle) QuotaStatus() (active, limit int) {
	m.quota.mu.Lock()
	defer m.quota.mu.Unlock()
	return m.quota.Active, m.quota.Limit
}

// SweepExpired scans tracked subscriptions and expires due ones (scaffold ticker target).
func (m *SubscriptionLifecycle) SweepExpired(now time.Time) {
	m.mu.Lock()
	due := make([]string, 0)
	for id, meta := range m.meta {
		if meta.ExpireAt != nil && !meta.ExpireAt.After(now) {
			due = append(due, id)
		}
	}
	m.mu.Unlock()
	for _, id := range due {
		m.Expire(id)
	}
}
