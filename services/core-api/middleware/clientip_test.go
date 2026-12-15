package middleware

import (
	"net/http"
	"testing"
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
