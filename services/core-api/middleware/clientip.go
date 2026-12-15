package middleware

import (
	"net"
	"net/http"
	"os"
	"strings"
)

// TrustedRealIP sets RemoteAddr from the connecting peer. X-Forwarded-For and
// X-Real-IP are honored only when that peer is listed in GEO_TRUSTED_PROXIES
// (comma-separated IPs or CIDRs). A header from any other peer is ignored.
func TrustedRealIP(next http.Handler) http.Handler {
	trusted := parseTrustedProxies(os.Getenv("GEO_TRUSTED_PROXIES"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := resolveClientIP(r, trusted); ip != "" {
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

func parseTrustedProxies(raw string) []*net.IPNet {
	var nets []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if ip := net.ParseIP(part); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, network, err := net.ParseCIDR(part)
		if err == nil {
			nets = append(nets, network)
		}
	}
	return nets
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	for _, network := range nets {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
