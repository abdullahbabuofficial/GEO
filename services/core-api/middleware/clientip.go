package middleware

import (
	"context"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// TrustedRealIP sets RemoteAddr from the connecting peer. X-Forwarded-For and
// X-Real-IP are honored only when that peer is a trusted proxy: an address in
// GEO_TRUSTED_PROXIES, or the current address of a name in
// GEO_TRUSTED_PROXY_HOSTS (Compose sets this to nginx). A header from any
// other peer is ignored.
func TrustedRealIP(next http.Handler) http.Handler {
	// Resolve proxy hostnames once, before the handler is served, so the
	// first request already knows nginx. Later refreshes stay off this path.
	proxies := newTrustedProxies(os.Getenv("GEO_TRUSTED_PROXIES"), os.Getenv("GEO_TRUSTED_PROXY_HOSTS"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := resolveClientIP(r, proxies.current()); ip != "" {
			r.RemoteAddr = net.JoinHostPort(ip, "0")
		}
		next.ServeHTTP(w, r)
	})
}

// ClientIP is the address TrustedRealIP stored on the request.
func ClientIP(r *http.Request) string {
	return peerIP(r.RemoteAddr)
}

func resolveClientIP(r *http.Request, trusted []*net.IPNet) string {
	peer := net.ParseIP(peerIP(r.RemoteAddr))
	if peer == nil {
		return ""
	}
	if !ipInNets(peer, trusted) {
		return peer.String()
	}
	for _, cand := range forwardedClients(r.Header.Get("X-Forwarded-For")) {
		ip := net.ParseIP(cand)
		if ip == nil || ipInNets(ip, trusted) {
			continue
		}
		return ip.String()
	}
	if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil && !ipInNets(ip, trusted) {
		return ip.String()
	}
	return peer.String()
}

// forwardedClients walks X-Forwarded-For from the right. Nginx appends the
// address it saw, so the rightmost untrusted hop is the client.
func forwardedClients(xff string) []string {
	parts := strings.Split(xff, ",")
	out := make([]string, 0, len(parts))
	for i := len(parts) - 1; i >= 0; i-- {
		if part := strings.TrimSpace(parts[i]); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func peerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return strings.TrimSpace(remoteAddr)
	}
	return host
}

type trustedProxies struct {
	static  []*net.IPNet
	hosts   []string
	lookup  func(context.Context, string) ([]string, error)
	timeout time.Duration

	mu         sync.Mutex
	byHost     map[string][]*net.IPNet
	until      time.Time
	refreshing atomic.Bool
}

func newTrustedProxies(cidrs, hosts string) *trustedProxies {
	return newTrustedProxiesLookup(cidrs, hosts, 200*time.Millisecond, net.DefaultResolver.LookupHost)
}

func newTrustedProxiesLookup(cidrs, hosts string, timeout time.Duration, lookup func(context.Context, string) ([]string, error)) *trustedProxies {
	var names []string
	for _, host := range strings.Split(hosts, ",") {
		if host = strings.TrimSpace(host); host != "" {
			names = append(names, host)
		}
	}
	set := &trustedProxies{
		static:  parseTrustedProxies(cidrs),
		hosts:   names,
		lookup:  lookup,
		timeout: timeout,
		byHost:  map[string][]*net.IPNet{},
	}
	if len(names) == 0 {
		set.until = time.Now().Add(24 * time.Hour)
		return set
	}
	set.refresh()
	return set
}

func (t *trustedProxies) current() []*net.IPNet {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	fresh := time.Now().Before(t.until)
	out := t.snapshotLocked()
	t.mu.Unlock()
	if !fresh && t.refreshing.CompareAndSwap(false, true) {
		go func() {
			defer t.refreshing.Store(false)
			t.refresh()
		}()
	}
	return out
}

func (t *trustedProxies) snapshotLocked() []*net.IPNet {
	out := append([]*net.IPNet{}, t.static...)
	for _, host := range t.hosts {
		out = append(out, t.byHost[host]...)
	}
	return out
}

func (t *trustedProxies) refresh() {
	t.mu.Lock()
	hosts := append([]string(nil), t.hosts...)
	lookup := t.lookup
	timeout := t.timeout
	t.mu.Unlock()
	if lookup == nil {
		lookup = net.DefaultResolver.LookupHost
	}
	if timeout <= 0 {
		timeout = 200 * time.Millisecond
	}
	type resolvedHost struct {
		host string
		nets []*net.IPNet
	}
	var updated []resolvedHost
	failed := 0
	for _, host := range hosts {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		ips, err := lookup(ctx, host)
		cancel()
		if err != nil {
			failed++
			continue
		}
		var nets []*net.IPNet
		for _, raw := range ips {
			if ip := net.ParseIP(raw); ip != nil {
				nets = append(nets, ipNet(ip))
			}
		}
		updated = append(updated, resolvedHost{host: host, nets: nets})
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.byHost == nil {
		t.byHost = map[string][]*net.IPNet{}
	}
	for _, item := range updated {
		t.byHost[item.host] = item.nets
	}
	if failed == 0 {
		t.until = time.Now().Add(30 * time.Second)
		return
	}
	// A miss keeps that host's last addresses and is retried soon. A sibling
	// that resolved is kept, and is not cached as if every host succeeded.
	t.until = time.Now().Add(time.Second)
}

func parseTrustedProxies(raw string) []*net.IPNet {
	var nets []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if ip := net.ParseIP(part); ip != nil {
			nets = append(nets, ipNet(ip))
			continue
		}
		_, network, err := net.ParseCIDR(part)
		if err == nil {
			nets = append(nets, network)
		}
	}
	return nets
}

func ipNet(ip net.IP) *net.IPNet {
	bits := 32
	if ip.To4() == nil {
		bits = 128
	}
	return &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	for _, network := range nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
