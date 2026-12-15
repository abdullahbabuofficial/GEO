package middleware

import (
	"context"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// trustedProxySet is the static CIDRs plus the last resolved address of each
// configured proxy hostname. A lookup failure does not trust every peer: the
// name contributes nothing until it resolves, and a later miss keeps that
// name's last host route.
type trustedProxySet struct {
	static  []*net.IPNet
	hosts   []string
	lookup  func(context.Context, string) ([]string, error)
	timeout time.Duration

	mu         sync.Mutex
	byHost     map[string][]*net.IPNet
	until      time.Time
	refreshing atomic.Bool
}

func newTrustedProxySet(cidrs, hosts string) *trustedProxySet {
	return newTrustedProxySetLookup(cidrs, hosts, 200*time.Millisecond, net.DefaultResolver.LookupHost)
}

func newTrustedProxySetLookup(cidrs, hosts string, timeout time.Duration, lookup func(context.Context, string) ([]string, error)) *trustedProxySet {
	static, names := splitProxySpec(cidrs)
	for _, host := range strings.Split(hosts, ",") {
		if host = strings.TrimSpace(host); host != "" {
			names = append(names, host)
		}
	}
	if len(static) == 0 && len(names) == 0 {
		static = parseCIDRs(defaultTrustedProxyCIDRs)
	}
	set := &trustedProxySet{
		static:  static,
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

// splitProxySpec keeps IP and CIDR entries as static nets. Anything else is a
// hostname to resolve. An unresolvable name is not turned into a wildcard.
func splitProxySpec(raw string) (nets []*net.IPNet, hosts []string) {
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			if _, ipNet, err := net.ParseCIDR(part); err == nil {
				nets = append(nets, ipNet)
				continue
			}
		}
		if ip := net.ParseIP(part); ip != nil {
			nets = append(nets, ipNet(ip))
			continue
		}
		hosts = append(hosts, part)
	}
	return nets, hosts
}

func (t *trustedProxySet) current() []*net.IPNet {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	fresh := time.Now().Before(t.until)
	out := t.snapshotLocked()
	t.mu.Unlock()
	if !fresh && len(t.hosts) > 0 && t.refreshing.CompareAndSwap(false, true) {
		go func() {
			defer t.refreshing.Store(false)
			t.refresh()
		}()
	}
	return out
}

func (t *trustedProxySet) snapshotLocked() []*net.IPNet {
	out := append([]*net.IPNet{}, t.static...)
	for _, host := range t.hosts {
		out = append(out, t.byHost[host]...)
	}
	return out
}

func (t *trustedProxySet) refresh() {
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
		// One address is that host route. Zero or several addresses fail
		// closed: the name adds no trust, so a spoofed XFF is ignored.
		if len(nets) != 1 {
			nets = nil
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
	// A miss keeps that host's last addresses and is retried soon.
	t.until = time.Now().Add(time.Second)
}

func ipNet(ip net.IP) *net.IPNet {
	bits := 32
	if ip.To4() == nil {
		bits = 128
	}
	return &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}
}
