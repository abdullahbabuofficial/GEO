package auth

import (
	"context"
	"net/url"
	"strings"
)

type requestOriginContextKey struct{}

// WithRequestOrigin attaches the HTTP Origin header (when present) to ctx so
// WebAuthn ceremonies can select an allowlisted RP ID matching the caller's origin.
func WithRequestOrigin(ctx context.Context, origin string) context.Context {
	trimmed := strings.TrimSpace(origin)
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, requestOriginContextKey{}, trimmed)
}

// RequestOriginFrom returns the HTTP Origin attached via WithRequestOrigin, if any.
func RequestOriginFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(requestOriginContextKey{}).(string)
	return v
}

func canonicalOrigin(raw string) (origin string, hostname string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", false
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", "", false
	}
	hostname = strings.ToLower(u.Hostname())
	if hostname == "" {
		return "", "", false
	}
	host := strings.ToLower(u.Host)
	port := u.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		host = hostname
	}
	return scheme + "://" + host, hostname, true
}

// ForwardedOrigin reconstructs the external origin from the headers nginx
// sets after normalizing Host to $host. hostHeader is X-Forwarded-Host or Host
// (hostname, or hostname:port). port is X-Forwarded-Port and is appended only
// when hostHeader has no port and the port is not the scheme default.
// https://host.tailnet.ts.net with port 443 stays without a port.
// https://host.tailnet.ts.net with port 8443 keeps :8443.
func ForwardedOrigin(proto, hostHeader, port string) (string, bool) {
	scheme := strings.ToLower(strings.TrimSpace(proto))
	if scheme == "" {
		scheme = "https"
	}
	if scheme != "https" && scheme != "http" {
		return "", false
	}
	hostHeader = strings.TrimSpace(hostHeader)
	if hostHeader == "" {
		return "", false
	}
	// url.Parse needs a scheme to split host and port reliably, including IPv6.
	parsed, err := url.Parse(scheme + "://" + hostHeader)
	if err != nil || parsed.Hostname() == "" {
		return "", false
	}
	hostname := strings.ToLower(parsed.Hostname())
	hostPort := parsed.Port()
	if hostPort == "" {
		hostPort = strings.TrimSpace(port)
	}
	if hostPort == "80" && scheme == "http" || hostPort == "443" && scheme == "https" || hostPort == "" {
		return scheme + "://" + hostname, true
	}
	return scheme + "://" + hostname + ":" + hostPort, true
}

// ResolveRPIDForContext selects the WebAuthn RP ID for ctx. When no request
// Origin is present in ctx, it returns the configured default s.RPID. When an
// Origin is present, it must match s.RPOrigins; subdomains of s.RPID keep s.RPID
// while distinct allowlisted origins (e.g. Tailscale Serve vs localhost) use
// that origin's hostname.
func (s *Service) ResolveRPIDForContext(ctx context.Context) (string, error) {
	defaultRPID := strings.ToLower(strings.TrimSpace(s.RPID))
	if defaultRPID == "" || len(s.RPOrigins) == 0 {
		return "", ErrUnauthorized
	}
	rawOrigin := RequestOriginFrom(ctx)
	if rawOrigin == "" {
		return defaultRPID, nil
	}
	reqOrigin, reqHostname, ok := canonicalOrigin(rawOrigin)
	if !ok {
		return "", ErrUnauthorized
	}
	matched := false
	for _, allowed := range s.RPOrigins {
		allowedOrigin, _, allowedOK := canonicalOrigin(allowed)
		if allowedOK && allowedOrigin == reqOrigin {
			matched = true
			break
		}
	}
	if !matched {
		return "", ErrUnauthorized
	}
	if reqHostname == defaultRPID || strings.HasSuffix(reqHostname, "."+defaultRPID) {
		return defaultRPID, nil
	}
	return reqHostname, nil
}
