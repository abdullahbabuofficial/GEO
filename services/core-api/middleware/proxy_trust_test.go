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
	before := req.RemoteAddr
	applyTrustedRealIP(req, nil)
	if req.RemoteAddr != before {
		t.Fatalf("untrusted peer used forwarded header: %s", req.RemoteAddr)
	}
}

func TestUnresolvedProxyHostDoesNotTrustEveryone(t *testing.T) {
	set := newTrustedProxySetLookup("", "nginx", time.Millisecond, func(context.Context, string) ([]string, error) {
		return nil, errors.New("no such host")
	})
	if nets := set.current(); len(nets) != 0 {
		t.Fatalf("unresolved nginx trusted %d networks", len(nets))
	}
	req := httptestRequest("203.0.113.9:1234")
	req.Header.Set("X-Forwarded-For", "198.51.100.8")
	applyTrustedRealIP(req, set.current())
	if req.RemoteAddr != "203.0.113.9:1234" {
		t.Fatalf("unresolved host trusted XFF: %s", req.RemoteAddr)
	}
}

func TestSeveralProxyAddressesDoNotTrustEveryone(t *testing.T) {
	set := newTrustedProxySetLookup("", "nginx", time.Millisecond, func(context.Context, string) ([]string, error) {
		return []string{"10.1.1.1", "10.2.2.2", "2001:db8::1"}, nil
	})
	if nets := set.current(); len(nets) != 0 {
		t.Fatalf("multi-address nginx trusted %d networks", len(nets))
	}
	proxied := httptestRequest("10.1.1.1:8080")
	proxied.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.20")
	applyTrustedRealIP(proxied, set.current())
	if proxied.RemoteAddr != "10.1.1.1:8080" {
		t.Fatalf("multi-address proxy trusted XFF: %s", proxied.RemoteAddr)
	}
}

func TestSingleProxyAddressTrustsRightmostClient(t *testing.T) {
	set := newTrustedProxySetLookup("", "nginx", time.Millisecond, func(context.Context, string) ([]string, error) {
		return []string{"10.1.1.1"}, nil
	})
	proxied := httptestRequest("10.1.1.1:8080")
	proxied.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.20")
	applyTrustedRealIP(proxied, set.current())
	if proxied.RemoteAddr != "203.0.113.20" {
		t.Fatalf("spoofed leftmost XFF was trusted: %s", proxied.RemoteAddr)
	}
}

func TestFailedProxyLookupKeepsLastAddress(t *testing.T) {
	set := newTrustedProxySetLookup("", "nginx", 20*time.Millisecond, func(context.Context, string) ([]string, error) {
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

func containsIP(nets []*net.IPNet, raw string) bool {
	ip := net.ParseIP(raw)
	for _, network := range nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func httptestRequest(remote string) *http.Request {
	req, _ := http.NewRequest(http.MethodPost, "http://core/api", nil)
	req.RemoteAddr = remote
	return req
}
