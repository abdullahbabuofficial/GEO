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

func TestFailedProxyLookupKeepsLastAddress(t *testing.T) {
	set := newTrustedProxies("", "nginx")
	set.lookup = func(context.Context, string) ([]string, error) {
		return []string{"10.8.8.8"}, nil
	}
	set.refresh()
	set.mu.Lock()
	set.until = time.Time{}
	set.mu.Unlock()
	set.lookup = func(context.Context, string) ([]string, error) {
		return nil, errors.New("dns")
	}
	set.refresh()
	nets := set.current()
	want := net.ParseIP("10.8.8.8")
	found := false
	for _, network := range nets {
		if network.Contains(want) {
			found = true
		}
	}
	if !found {
		t.Fatal("failed lookup cleared the last nginx address")
	}
}

func TestCurrentDoesNotBlockOnLookup(t *testing.T) {
	set := newTrustedProxies("10.9.9.9", "nginx")
	blocked := make(chan struct{})
	set.lookup = func(ctx context.Context, _ string) ([]string, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-blocked:
			return []string{"10.4.4.4"}, nil
		}
	}
	done := make(chan int, 1)
	go func() { done <- len(set.current()) }()
	select {
	case n := <-done:
		if n != 1 {
			t.Fatalf("current returned %d nets", n)
		}
	case <-time.After(150 * time.Millisecond):
		t.Fatal("current blocked on DNS")
	}
	close(blocked)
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
