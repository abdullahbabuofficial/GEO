package auth

import "time"

const (
	// Anonymous login and bootstrap share one budget. Step-up and registration
	// share another, so an anonymous flood cannot consume them.
	maxAnonymousCeremonies     = 48
	maxAuthenticatedCeremonies = 16
	// maxOutstandingCeremonies is the memory backstop across both budgets (64).
	maxOutstandingCeremonies     = maxAnonymousCeremonies + maxAuthenticatedCeremonies
	anonymousCeremoniesPerIP     = 8
	authenticatedCeremoniesPerIP = 30
	ceremonyRateWindow           = time.Minute
	// maxCeremonyRateKeys bounds the per-IP limiter. A rejected address is not
	// inserted. When the map is full, the quietest address is forgotten so a
	// rotating source cannot grow it without limit.
	maxCeremonyRateKeys = 128
)

type ceremonyRate struct {
	anonymous     []time.Time
	authenticated []time.Time
}

func pruneOutstanding(outstanding map[string]Ceremony, now time.Time) {
	for id, c := range outstanding {
		if !now.Before(c.ExpiresAt) {
			delete(outstanding, id)
		}
	}
}

func pruneRate(stamps []time.Time, now time.Time) []time.Time {
	out := stamps[:0]
	for _, ts := range stamps {
		if now.Sub(ts) < ceremonyRateWindow {
			out = append(out, ts)
		}
	}
	return out
}

func pruneCeremonyRates(rates map[string]*ceremonyRate, now time.Time) {
	for ip, rate := range rates {
		rate.anonymous = pruneRate(rate.anonymous, now)
		rate.authenticated = pruneRate(rate.authenticated, now)
		if len(rate.anonymous) == 0 && len(rate.authenticated) == 0 {
			delete(rates, ip)
		}
	}
}

func latestRateStamp(rate *ceremonyRate) time.Time {
	var latest time.Time
	for _, ts := range rate.anonymous {
		if ts.After(latest) {
			latest = ts
		}
	}
	for _, ts := range rate.authenticated {
		if ts.After(latest) {
			latest = ts
		}
	}
	return latest
}

func evictOldestRate(rates map[string]*ceremonyRate) {
	var oldestIP string
	var oldest time.Time
	for ip, rate := range rates {
		ts := latestRateStamp(rate)
		if oldestIP == "" || ts.Before(oldest) {
			oldestIP = ip
			oldest = ts
		}
	}
	if oldestIP != "" {
		delete(rates, oldestIP)
	}
}

func noteCeremonyRate(rates map[string]*ceremonyRate, ip string, authenticated bool, now time.Time) {
	rate := rates[ip]
	if rate == nil {
		if len(rates) >= maxCeremonyRateKeys {
			evictOldestRate(rates)
		}
		rate = &ceremonyRate{}
		rates[ip] = rate
	}
	if authenticated {
		rate.authenticated = append(rate.authenticated, now)
		return
	}
	rate.anonymous = append(rate.anonymous, now)
}

func countCeremonyClasses(outstanding map[string]Ceremony) (anonymous, authenticated int) {
	for _, c := range outstanding {
		if c.Authenticated {
			authenticated++
			continue
		}
		anonymous++
	}
	return anonymous, authenticated
}

// gateCeremony admits c into outstanding or returns ErrTooManyCeremonies.
// A rejected address is not inserted into rates. Existing ceremonies are never
// deleted to make room for a new one.
func gateCeremony(rates map[string]*ceremonyRate, outstanding map[string]Ceremony, c Ceremony, now time.Time) error {
	pruneOutstanding(outstanding, now)
	pruneCeremonyRates(rates, now)
	if _, replacing := outstanding[c.ID]; replacing {
		outstanding[c.ID] = c
		return nil
	}
	authn := c.Authenticated
	if c.ClientIP != "" {
		if rate := rates[c.ClientIP]; rate != nil {
			if authn && len(rate.authenticated) >= authenticatedCeremoniesPerIP {
				return ErrTooManyCeremonies
			}
			if !authn && len(rate.anonymous) >= anonymousCeremoniesPerIP {
				return ErrTooManyCeremonies
			}
		}
	}
	anonN, authN := countCeremonyClasses(outstanding)
	switch {
	case authn && authN >= maxAuthenticatedCeremonies:
		return ErrTooManyCeremonies
	case !authn && anonN >= maxAnonymousCeremonies:
		return ErrTooManyCeremonies
	case len(outstanding) >= maxOutstandingCeremonies:
		return ErrTooManyCeremonies
	}
	if c.ClientIP != "" {
		noteCeremonyRate(rates, c.ClientIP, authn, now)
	}
	outstanding[c.ID] = c
	return nil
}
