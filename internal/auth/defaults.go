package auth

import "time"

// Default TTLs exported for tests and callers that construct Service manually.
func DefaultSessionTTL() time.Duration  { return time.Hour }
func DefaultStepUpTTL() time.Duration   { return 10 * time.Minute }
func DefaultCeremonyTTL() time.Duration { return 5 * time.Minute }
