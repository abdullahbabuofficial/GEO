package auth

import "context"

type clientIPKey struct{}

type sessionBoundKey struct{}

// WithSessionBound marks a ceremony started from an authenticated session.
// Step-up and registration then use a separate budget from anonymous login.
func WithSessionBound(ctx context.Context) context.Context {
	return context.WithValue(ctx, sessionBoundKey{}, true)
}

// SessionBound reports whether WithSessionBound was set.
func SessionBound(ctx context.Context) bool {
	ok, _ := ctx.Value(sessionBoundKey{}).(bool)
	return ok
}

// WithClientIP attaches the trusted client address to the ceremony context.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

// ClientIPFrom returns the address stored by WithClientIP.
func ClientIPFrom(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}
