package middleware

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestResolveClientIPIgnoresUntrustedForwardedFor(t *testing.T) {
	req := httptestRequest("203.0.113.10:44321")
	req.Header.Set("X-Forwarded-For", "198.51.100.8, 203.0.113.10")
	req.Header.Set("X-Real-IP", "198.51.100.9")
	if got := resolveClientIP(req, nil); got != "203.0.113.10" {
		t.Fatalf("untrusted peer used forwarded header: %s", got)
	}
}

func TestNoProxyHostsKeepsStaticList(t *testing.T) {
	set := newTrustedProxies("10.9.9.9", "")
	if got := len(set.current()); got != 1 {
		t.Fatalf("static proxies: %d", got)
	}
}

func TestProxyHostResolvedBeforeFirstRequest(t *testing.T) {
	set := newTrustedProxiesLookup("", "nginx", 20*time.Millisecond, func(context.Context, string) ([]string, error) {
		return []string{"10.8.8.8"}, nil
	})
	req := httptestRequest("10.8.8.8:80")
	req.Header.Set("X-Forwarded-For", "198.51.100.8")
	if got := resolveClientIP(req, set.current()); got != "198.51.100.8" {
		t.Fatalf("first request did not trust the resolved proxy: %s", got)
	}
}

func TestFailedProxyLookupKeepsLastAddress(t *testing.T) {
	set := newTrustedProxiesLookup("", "nginx", 20*time.Millisecond, func(context.Context, string) ([]string, error) {
		return []string{"10.8.8.8"}, nil
	})
	set.lookup = func(context.Context, string) ([]string, error) {
		return nil, errors.New("dns")
	}
	set.refresh()
	if !containsIP(set.current(), "10.8.8.8") {
		t.Fatal("failed lookup cleared the last nginx address")
	}
}

func TestSlowProxyDoesNotDropLaterHost(t *testing.T) {
	set := newTrustedProxiesLookup("", "slow,fast", 20*time.Millisecond, func(_ context.Context, host string) ([]string, error) {
		if host == "slow" {
			return []string{"10.1.1.1"}, nil
		}
		return []string{"10.2.2.2"}, nil
	})
	set.lookup = func(ctx context.Context, host string) ([]string, error) {
		if host == "slow" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return []string{"10.3.3.3"}, nil
	}
	set.refresh()
	nets := set.current()
	if !containsIP(nets, "10.1.1.1") || !containsIP(nets, "10.3.3.3") {
		t.Fatal("partial lookup dropped a proxy address")
	}
	set.mu.Lock()
	retry := time.Until(set.until)
	set.mu.Unlock()
	if retry > 2*time.Second {
		t.Fatal("partial lookup was cached for the success interval")
	}
}

func TestCurrentDoesNotBlockOnLookup(t *testing.T) {
	set := newTrustedProxiesLookup("10.9.9.9", "nginx", 20*time.Millisecond, func(context.Context, string) ([]string, error) {
		return []string{"10.4.4.4"}, nil
	})
	set.mu.Lock()
	set.until = time.Time{}
	set.mu.Unlock()
	blocked := make(chan struct{})
	defer close(blocked)
	set.lookup = func(context.Context, string) ([]string, error) {
		<-blocked
		return []string{"10.5.5.5"}, nil
	}
	done := make(chan []*net.IPNet, 1)
	go func() { done <- set.current() }()
	select {
	case nets := <-done:
		if !containsIP(nets, "10.4.4.4") {
			t.Fatal("refresh dropped the last proxy address")
		}
	case <-time.After(50 * time.Millisecond):
		t.Fatal("current blocked on DNS")
	}
}

func containsIP(nets []*net.IPNet, raw string) bool {
	ip := net.ParseIP(raw)
	for _, network := range nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func TestResolveClientIPTrustsProxyHop(t *testing.T) {
	trusted := parseTrustedProxies("10.0.0.5, 10.0.0.0/8")
	req := httptestRequest("10.0.0.5:8080")
	req.Header.Set("X-Forwarded-For", "198.51.100.8, 203.0.113.20")
	if got := resolveClientIP(req, trusted); got != "203.0.113.20" {
		t.Fatalf("client from trusted proxy: %s", got)
	}
}

func httptestRequest(remote string) *http.Request {
	req, _ := http.NewRequest(http.MethodPost, "http://core/api", nil)
	req.RemoteAddr = remote
	return req
}
