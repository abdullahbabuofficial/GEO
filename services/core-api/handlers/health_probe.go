package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	// DefaultHealthProbeTimeout is the default per-dependency probe timeout.
	DefaultHealthProbeTimeout = 1500 * time.Millisecond
	// DefaultHealthOverallTimeout is the default total timeout budget for all concurrent probes.
	DefaultHealthOverallTimeout = 2 * time.Second
	// DefaultHealthCacheTTL is the default cache duration for admin health snapshots.
	DefaultHealthCacheTTL = 5 * time.Second
)

// HealthProbeConfig configures concurrent live health probing for GET /api/v1/admin/health.
type HealthProbeConfig struct {
	IngestGatewayURL  string
	CamaraBridgeURL   string
	CamaraUpstreamURL string
	CamaraMode        string
	PerProbeTimeout   time.Duration
	OverallTimeout    time.Duration
	CacheTTL          time.Duration
	HTTPClient        *http.Client
}

// AdminHealthComponent describes a single probed dependency in AdminHealth.
type AdminHealthComponent struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
	CheckedAt string `json:"checked_at"`
	Simulated bool   `json:"simulated,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// HealthSnapshot is the cached aggregate health response returned by GET /api/v1/admin/health.
type HealthSnapshot struct {
	Status     string                 `json:"status"`
	CheckedAt  string                 `json:"checked_at"`
	Components []AdminHealthComponent `json:"components"`
	Version    string                 `json:"version"`
}

type inFlightHealthProbe struct {
	done chan struct{}
	snap HealthSnapshot
}

// HealthProber performs concurrent, timeout-bounded, cached health probes with in-flight coalescing.
type HealthProber struct {
	cfg    HealthProbeConfig
	client *http.Client

	mu       sync.Mutex
	cached   *HealthSnapshot
	cachedAt time.Time
	inFlight *inFlightHealthProbe
}

// HealthProbeConfigFromEnv builds a HealthProbeConfig from environment variables
// with host-run defaults suitable for main.go.
func HealthProbeConfigFromEnv() HealthProbeConfig {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("CAMARA_MODE")))
	if mode == "" {
		mode = "simulator"
	}

	ingestURL := strings.TrimSpace(os.Getenv("INGEST_GATEWAY_HEALTH_URL"))
	if ingestURL == "" {
		ingestURL = "http://localhost:8081/healthz"
	}

	bridgeURL := strings.TrimSpace(os.Getenv("CAMARA_BRIDGE_HEALTH_URL"))
	if bridgeURL == "" {
		bridgeURL = "http://localhost:8082/healthz"
	}

	upstreamURL := strings.TrimSpace(os.Getenv("CAMARA_UPSTREAM_HEALTH_URL"))
	if upstreamURL == "" && mode == "simulator" && !isProductionEnv() {
		if simBase := strings.TrimSpace(os.Getenv("CAMARA_SIMULATOR_URL")); simBase != "" {
			upstreamURL = strings.TrimRight(simBase, "/") + "/healthz"
		} else {
			upstreamURL = "http://localhost:8090/healthz"
		}
	}

	return HealthProbeConfig{
		IngestGatewayURL:  ingestURL,
		CamaraBridgeURL:   bridgeURL,
		CamaraUpstreamURL: upstreamURL,
		CamaraMode:        mode,
		PerProbeTimeout:   DefaultHealthProbeTimeout,
		OverallTimeout:    DefaultHealthOverallTimeout,
		CacheTTL:          DefaultHealthCacheTTL,
	}
}

// NewHealthProber constructs a HealthProber with normalized defaults and a hardened HTTP client.
func NewHealthProber(cfg HealthProbeConfig) *HealthProber {
	cfg.IngestGatewayURL = strings.TrimSpace(cfg.IngestGatewayURL)
	cfg.CamaraBridgeURL = strings.TrimSpace(cfg.CamaraBridgeURL)
	cfg.CamaraUpstreamURL = strings.TrimSpace(cfg.CamaraUpstreamURL)
	cfg.CamaraMode = strings.ToLower(strings.TrimSpace(cfg.CamaraMode))
	if cfg.CamaraMode == "" {
		cfg.CamaraMode = "simulator"
	}
	if cfg.PerProbeTimeout <= 0 {
		cfg.PerProbeTimeout = DefaultHealthProbeTimeout
	}
	if cfg.OverallTimeout <= 0 {
		cfg.OverallTimeout = DefaultHealthOverallTimeout
	}
	if cfg.PerProbeTimeout > cfg.OverallTimeout {
		cfg.PerProbeTimeout = cfg.OverallTimeout
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = DefaultHealthCacheTTL
	}

	client := cfg.HTTPClient
	if client == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.MaxIdleConns = 16
		tr.MaxIdleConnsPerHost = 4
		tr.IdleConnTimeout = 30 * time.Second
		client = &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	return &HealthProber{
		cfg:    cfg,
		client: client,
	}
}

// Probe returns a cached or freshly probed HealthSnapshot, coalescing concurrent callers.
func (p *HealthProber) Probe(ctx context.Context, db *pgxpool.Pool, rdb *redis.Client) HealthSnapshot {
	now := time.Now().UTC()
	ttl := p.cfg.CacheTTL

	p.mu.Lock()
	if p.cached != nil && ttl > 0 && now.Sub(p.cachedAt) < ttl {
		snap := cloneHealthSnapshot(*p.cached)
		p.mu.Unlock()
		return snap
	}
	if p.inFlight != nil {
		call := p.inFlight
		p.mu.Unlock()
		select {
		case <-call.done:
			return cloneHealthSnapshot(call.snap)
		case <-ctx.Done():
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.cached != nil {
				return cloneHealthSnapshot(*p.cached)
			}
			return HealthSnapshot{
				Status:     "degraded",
				CheckedAt:  now.Format(time.RFC3339),
				Components: []AdminHealthComponent{},
				Version:    os.Getenv("GEO_VERSION"),
			}
		}
	}
	call := &inFlightHealthProbe{done: make(chan struct{})}
	p.inFlight = call
	p.mu.Unlock()

	var snap HealthSnapshot
	completed := false
	defer func() {
		if !completed {
			p.mu.Lock()
			call.snap = HealthSnapshot{
				Status:     "degraded",
				CheckedAt:  time.Now().UTC().Format(time.RFC3339),
				Components: []AdminHealthComponent{},
				Version:    os.Getenv("GEO_VERSION"),
			}
			p.inFlight = nil
			close(call.done)
			p.mu.Unlock()
		}
	}()

	snap = p.runProbes(db, rdb)
	completed = true

	p.mu.Lock()
	call.snap = snap
	if ttl > 0 {
		cp := cloneHealthSnapshot(snap)
		p.cached = &cp
		p.cachedAt = time.Now().UTC()
	}
	p.inFlight = nil
	close(call.done)
	p.mu.Unlock()

	return cloneHealthSnapshot(snap)
}

func (p *HealthProber) runProbes(db *pgxpool.Pool, rdb *redis.Client) HealthSnapshot {
	overallCtx, overallCancel := context.WithTimeout(context.Background(), p.cfg.OverallTimeout)
	defer overallCancel()

	startUTC := time.Now().UTC()
	components := make([]AdminHealthComponent, 6)
	components[0] = AdminHealthComponent{
		Name:      "core-api",
		Status:    "ok",
		LatencyMs: 0,
		CheckedAt: startUTC.Format(time.RFC3339),
	}

	isSimulated := p.cfg.CamaraMode != "provider"

	var wg sync.WaitGroup
	wg.Add(5)

	go func() {
		defer wg.Done()
		components[1] = p.probeHTTP(overallCtx, "ingest-gateway", p.cfg.IngestGatewayURL, false)
	}()

	go func() {
		defer wg.Done()
		components[2] = p.probeHTTP(overallCtx, "camara-bridge", p.cfg.CamaraBridgeURL, false)
	}()

	go func() {
		defer wg.Done()
		components[3] = p.probePostgres(overallCtx, db)
	}()

	go func() {
		defer wg.Done()
		components[4] = p.probeRedis(overallCtx, rdb)
	}()

	go func() {
		defer wg.Done()
		components[5] = p.probeHTTP(overallCtx, "camara-upstream", p.cfg.CamaraUpstreamURL, isSimulated)
	}()

	wg.Wait()

	overall := "ok"
	for _, c := range components {
		if c.Status != "ok" {
			overall = "degraded"
			break
		}
	}

	return HealthSnapshot{
		Status:     overall,
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
		Components: components,
		Version:    os.Getenv("GEO_VERSION"),
	}
}

func (p *HealthProber) probePostgres(parent context.Context, db *pgxpool.Pool) AdminHealthComponent {
	if db == nil {
		checkedAt := time.Now().UTC().Format(time.RFC3339)
		if strings.TrimSpace(os.Getenv("DATABASE_URL")) == "" && !isProductionEnv() {
			return AdminHealthComponent{
				Name:      "postgres",
				Status:    "ok",
				LatencyMs: 0,
				CheckedAt: checkedAt,
				Detail:    "in-memory mode",
			}
		}
		return AdminHealthComponent{
			Name:      "postgres",
			Status:    "down",
			LatencyMs: 0,
			CheckedAt: checkedAt,
			Detail:    "database unavailable",
		}
	}

	ctx, cancel := context.WithTimeout(parent, p.cfg.PerProbeTimeout)
	defer cancel()

	start := time.Now()
	err := db.Ping(ctx)
	latency := time.Since(start).Milliseconds()
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		return AdminHealthComponent{
			Name:      "postgres",
			Status:    "down",
			LatencyMs: latency,
			CheckedAt: checkedAt,
			Detail:    pingFailureDetail(err),
		}
	}
	return AdminHealthComponent{
		Name:      "postgres",
		Status:    "ok",
		LatencyMs: latency,
		CheckedAt: checkedAt,
	}
}

func (p *HealthProber) probeRedis(parent context.Context, rdb *redis.Client) AdminHealthComponent {
	if rdb == nil {
		checkedAt := time.Now().UTC().Format(time.RFC3339)
		if strings.TrimSpace(os.Getenv("REDIS_URL")) == "" {
			if !isProductionEnv() {
				return AdminHealthComponent{
					Name:      "redis",
					Status:    "ok",
					LatencyMs: 0,
					CheckedAt: checkedAt,
					Detail:    "in-memory mode",
				}
			}
			return AdminHealthComponent{
				Name:      "redis",
				Status:    "degraded",
				LatencyMs: 0,
				CheckedAt: checkedAt,
				Detail:    "not configured",
			}
		}
		return AdminHealthComponent{
			Name:      "redis",
			Status:    "down",
			LatencyMs: 0,
			CheckedAt: checkedAt,
			Detail:    "client unavailable",
		}
	}

	ctx, cancel := context.WithTimeout(parent, p.cfg.PerProbeTimeout)
	defer cancel()

	start := time.Now()
	err := rdb.Ping(ctx).Err()
	latency := time.Since(start).Milliseconds()
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		return AdminHealthComponent{
			Name:      "redis",
			Status:    "down",
			LatencyMs: latency,
			CheckedAt: checkedAt,
			Detail:    pingFailureDetail(err),
		}
	}
	return AdminHealthComponent{
		Name:      "redis",
		Status:    "ok",
		LatencyMs: latency,
		CheckedAt: checkedAt,
	}
}

func (p *HealthProber) probeHTTP(parent context.Context, name, rawURL string, simulated bool) AdminHealthComponent {
	if rawURL == "" {
		detail := "not configured"
		if name == "camara-upstream" {
			if simulated {
				detail = "simulator not configured"
			} else {
				detail = "provider upstream not configured"
			}
		}
		return AdminHealthComponent{
			Name:      name,
			Status:    "degraded",
			LatencyMs: 0,
			CheckedAt: time.Now().UTC().Format(time.RFC3339),
			Simulated: simulated,
			Detail:    detail,
		}
	}

	if err := validateProbeURL(rawURL); err != nil {
		return AdminHealthComponent{
			Name:      name,
			Status:    "down",
			LatencyMs: 0,
			CheckedAt: time.Now().UTC().Format(time.RFC3339),
			Simulated: simulated,
			Detail:    "invalid probe url",
		}
	}

	ctx, cancel := context.WithTimeout(parent, p.cfg.PerProbeTimeout)
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return AdminHealthComponent{
			Name:      name,
			Status:    "down",
			LatencyMs: time.Since(start).Milliseconds(),
			CheckedAt: time.Now().UTC().Format(time.RFC3339),
			Simulated: simulated,
			Detail:    "invalid probe url",
		}
	}
	// Never attach credentials or sensitive headers on health probes.
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "geo-sentinel-core-api-health/1")

	resp, err := p.client.Do(req)
	latency := time.Since(start).Milliseconds()
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		detail := "unreachable"
		if isTimeoutErr(err) {
			detail = "probe timeout"
		}
		if simulated {
			if isTimeoutErr(err) {
				detail = "simulator timeout"
			} else {
				detail = "simulator unreachable"
			}
		}
		return AdminHealthComponent{
			Name:      name,
			Status:    "down",
			LatencyMs: latency,
			CheckedAt: checkedAt,
			Simulated: simulated,
			Detail:    detail,
		}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		detail := ""
		if simulated {
			detail = "simulator"
		}
		return AdminHealthComponent{
			Name:      name,
			Status:    "ok",
			LatencyMs: latency,
			CheckedAt: checkedAt,
			Simulated: simulated,
			Detail:    detail,
		}
	}

	detail := fmt.Sprintf("http %d", resp.StatusCode)
	if simulated {
		detail = fmt.Sprintf("simulator http %d", resp.StatusCode)
	}
	return AdminHealthComponent{
		Name:      name,
		Status:    "down",
		LatencyMs: latency,
		CheckedAt: checkedAt,
		Simulated: simulated,
		Detail:    detail,
	}
}

func validateProbeURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("unsupported scheme")
	}
	if u.Host == "" {
		return errors.New("missing host")
	}
	if u.User != nil {
		return errors.New("embedded credentials disallowed")
	}
	return nil
}

func isTimeoutErr(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func pingFailureDetail(err error) string {
	if isTimeoutErr(err) {
		return "probe timeout"
	}
	return "ping failed"
}

func isProductionEnv() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}

func cloneHealthSnapshot(s HealthSnapshot) HealthSnapshot {
	cp := s
	if s.Components != nil {
		cp.Components = make([]AdminHealthComponent, len(s.Components))
		copy(cp.Components, s.Components)
	}
	return cp
}
