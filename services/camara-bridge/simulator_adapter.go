package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// SimulatorAdapter talks to the local CAMARA r4.3 simulator.
type SimulatorAdapter struct {
	baseURL      string
	clientID     string
	clientSecret string
	http         *http.Client

	mu    sync.Mutex
	token string
	exp   time.Time
}

func NewSimulatorAdapter(baseURL, clientID, clientSecret string) *SimulatorAdapter {
	return &SimulatorAdapter{
		baseURL:      baseURL,
		clientID:     clientID,
		clientSecret: clientSecret,
		http:         &http.Client{Timeout: 10 * time.Second},
	}
}

func (a *SimulatorAdapter) Mode() string { return ModeSimulator }

func (a *SimulatorAdapter) ensureToken(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && time.Now().Before(a.exp.Add(-30*time.Second)) {
		return a.token, nil
	}
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", a.clientID)
	form.Set("client_secret", a.clientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/oauth2/v1/token", bytes.NewBufferString(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("simulator token: status %d", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	a.token = out.AccessToken
	ttl := out.ExpiresIn
	if ttl <= 0 {
		ttl = 3600
	}
	a.exp = time.Now().Add(time.Duration(ttl) * time.Second)
	return a.token, nil
}

func (a *SimulatorAdapter) doJSON(ctx context.Context, method, path string, in any, out any) error {
	token, err := a.ensureToken(ctx)
	if err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("simulator %s %s: status %d", method, path, resp.StatusCode)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (a *SimulatorAdapter) VerifyLocation(ctx context.Context, req VerifyLocationRequest) (VerifyLocationResult, error) {
	// Location Verification 3.1.0
	payload := map[string]any{
		"device": map[string]string{"phoneNumber": req.PhoneNumber},
		"area": map[string]any{
			"areaType": "CIRCLE",
			"center":   map[string]float64{"latitude": req.Latitude, "longitude": req.Longitude},
			"radius":   req.RadiusM,
		},
	}
	if req.MaxAgeSec != nil {
		payload["maxAge"] = *req.MaxAgeSec
	}
	var raw struct {
		VerificationResult string `json:"verificationResult"`
		MatchRate          *int   `json:"matchRate"`
		LastLocationTime   string `json:"lastLocationTime"`
		Mode               string `json:"mode"`
	}
	if err := a.doJSON(ctx, http.MethodPost, "/location-verification/v1/verify", payload, &raw); err != nil {
		return VerifyLocationResult{}, err
	}
	mode := raw.Mode
	if mode == "" {
		mode = ModeSimulator
	}
	return VerifyLocationResult{
		VerificationResult: raw.VerificationResult,
		MatchRate:          raw.MatchRate,
		LastLocationTime:   raw.LastLocationTime,
		Mode:               mode,
	}, nil
}

func (a *SimulatorAdapter) CheckSIMSwap(ctx context.Context, req SIMSwapRequest) (SIMSwapResult, error) {
	// SIM Swap 2.2.0
	payload := map[string]any{"phoneNumber": req.PhoneNumber}
	if req.MaxAgeHours != nil {
		payload["maxAge"] = *req.MaxAgeHours
	}
	var raw struct {
		Swapped         bool   `json:"swapped"`
		LatestSimChange string `json:"latestSimChange"`
		Mode            string `json:"mode"`
	}
	if err := a.doJSON(ctx, http.MethodPost, "/sim-swap/v2/check", payload, &raw); err != nil {
		return SIMSwapResult{}, err
	}
	mode := raw.Mode
	if mode == "" {
		mode = ModeSimulator
	}
	return SIMSwapResult{Swapped: raw.Swapped, LatestSimChange: raw.LatestSimChange, Mode: mode}, nil
}

func (a *SimulatorAdapter) CreateGeofenceSubscription(ctx context.Context, req CreateSubscriptionRequest) (Subscription, error) {
	// Geofencing Subscriptions 0.6.0 — circles only.
	types := req.Types
	if len(types) == 0 {
		types = []string{
			"org.camaraproject.geofencing.v0.area-entered",
			"org.camaraproject.geofencing.v0.area-left",
		}
	}
	payload := map[string]any{
		"protocol": "HTTP",
		"sink":     req.SinkURL,
		"types":    types,
		"config": map[string]any{
			"subscriptionDetail": map[string]any{
				"device": map[string]string{"phoneNumber": req.PhoneNumber},
				"area": map[string]any{
					"areaType": "CIRCLE",
					"center": map[string]float64{
						"latitude":  req.Area.Latitude,
						"longitude": req.Area.Longitude,
					},
					"radius": req.Area.RadiusM,
				},
			},
		},
	}
	if req.ExpireAt != nil {
		cfg := payload["config"].(map[string]any)
		cfg["subscriptionExpireTime"] = req.ExpireAt.UTC().Format(time.RFC3339)
	}
	var raw struct {
		ID        string     `json:"id"`
		Sink      string     `json:"sink"`
		Types     []string   `json:"types"`
		Status    string     `json:"status"`
		StartsAt  time.Time  `json:"startsAt"`
		ExpiresAt *time.Time `json:"expiresAt"`
		Mode      string     `json:"mode"`
	}
	if err := a.doJSON(ctx, http.MethodPost, "/geofencing/v0.6/subscriptions", payload, &raw); err != nil {
		return Subscription{}, err
	}
	mode := raw.Mode
	if mode == "" {
		mode = ModeSimulator
	}
	return Subscription{
		ID: raw.ID, Sink: raw.Sink, Types: raw.Types, Status: raw.Status,
		StartsAt: raw.StartsAt, ExpiresAt: raw.ExpiresAt, Mode: mode,
	}, nil
}

func (a *SimulatorAdapter) GetGeofenceSubscription(ctx context.Context, id string) (Subscription, error) {
	var raw struct {
		ID        string     `json:"id"`
		Sink      string     `json:"sink"`
		Types     []string   `json:"types"`
		Status    string     `json:"status"`
		StartsAt  time.Time  `json:"startsAt"`
		ExpiresAt *time.Time `json:"expiresAt"`
		Mode      string     `json:"mode"`
	}
	if err := a.doJSON(ctx, http.MethodGet, "/geofencing/v0.6/subscriptions/"+id, nil, &raw); err != nil {
		return Subscription{}, err
	}
	mode := raw.Mode
	if mode == "" {
		mode = ModeSimulator
	}
	return Subscription{
		ID: raw.ID, Sink: raw.Sink, Types: raw.Types, Status: raw.Status,
		StartsAt: raw.StartsAt, ExpiresAt: raw.ExpiresAt, Mode: mode,
	}, nil
}

func (a *SimulatorAdapter) DeleteGeofenceSubscription(ctx context.Context, id string) error {
	return a.doJSON(ctx, http.MethodDelete, "/geofencing/v0.6/subscriptions/"+id, nil, nil)
}

func (a *SimulatorAdapter) ListGeofenceSubscriptions(ctx context.Context) ([]Subscription, error) {
	var raw struct {
		Subscriptions []struct {
			ID        string     `json:"id"`
			Sink      string     `json:"sink"`
			Types     []string   `json:"types"`
			Status    string     `json:"status"`
			StartsAt  time.Time  `json:"startsAt"`
			ExpiresAt *time.Time `json:"expiresAt"`
			Mode      string     `json:"mode"`
		} `json:"subscriptions"`
	}
	if err := a.doJSON(ctx, http.MethodGet, "/geofencing/v0.6/subscriptions", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]Subscription, 0, len(raw.Subscriptions))
	for _, s := range raw.Subscriptions {
		mode := s.Mode
		if mode == "" {
			mode = ModeSimulator
		}
		out = append(out, Subscription{
			ID: s.ID, Sink: s.Sink, Types: s.Types, Status: s.Status,
			StartsAt: s.StartsAt, ExpiresAt: s.ExpiresAt, Mode: mode,
		})
	}
	return out, nil
}

// ProviderStub is a placeholder for a future live CAMARA Provider integration.
type ProviderStub struct{}

func (ProviderStub) Mode() string { return ModeProvider }

func (ProviderStub) VerifyLocation(context.Context, VerifyLocationRequest) (VerifyLocationResult, error) {
	return VerifyLocationResult{}, fmt.Errorf("provider mode not configured")
}
func (ProviderStub) CheckSIMSwap(context.Context, SIMSwapRequest) (SIMSwapResult, error) {
	return SIMSwapResult{}, fmt.Errorf("provider mode not configured")
}
func (ProviderStub) CreateGeofenceSubscription(context.Context, CreateSubscriptionRequest) (Subscription, error) {
	return Subscription{}, fmt.Errorf("provider mode not configured")
}
func (ProviderStub) GetGeofenceSubscription(context.Context, string) (Subscription, error) {
	return Subscription{}, fmt.Errorf("provider mode not configured")
}
func (ProviderStub) DeleteGeofenceSubscription(context.Context, string) error {
	return fmt.Errorf("provider mode not configured")
}
func (ProviderStub) ListGeofenceSubscriptions(context.Context) ([]Subscription, error) {
	return nil, fmt.Errorf("provider mode not configured")
}
