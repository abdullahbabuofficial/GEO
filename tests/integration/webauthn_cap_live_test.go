package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// primeGlobalCap fills a second core-api to the global ceremony cap and
// returns when that fill finished, plus the base URL. Recovery is checked
// after the 5 minute TTL. An empty URL means the case was skipped.
func (h *harness) primeGlobalCap() (time.Time, string) {
	base := os.Getenv("CAP_API_URL")
	if base == "" {
		h.note("global cap of 64", "SKIP", "CAP_API_URL unset")
		return time.Time{}, ""
	}
	c := newAPI(h.t, base, h.c.token)
	c.localIP = "127.0.0.2"
	if code, body, _ := c.call(http.MethodGet, "/api/v1/auth/me", nil, callOpt{}); code != http.StatusOK {
		h.fail("global cap bootstrap", fmt.Sprintf("me %d %s", code, oneLine(body)))
		return time.Time{}, ""
	}
	pk := newPasskey(h.t)
	code, body, _ := c.call(http.MethodPost, "/api/v1/auth/setup/options", map[string]any{"display_name": "Cap"}, callOpt{})
	if code != http.StatusOK {
		h.fail("global cap bootstrap", fmt.Sprintf("options %d %s", code, oneLine(body)))
		return time.Time{}, ""
	}
	var created creationOpts
	if err := json.Unmarshal(body, &created); err != nil {
		h.fail("global cap bootstrap", err.Error())
		return time.Time{}, ""
	}
	att := pk.none(h.rpID, h.origin, created.Challenge)
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": h.c.token,
		"display_name":    "Cap",
		"ceremony_id":     created.CeremonyID,
		"attestation":     att,
	}, callOpt{})
	if code != http.StatusCreated {
		h.fail("global cap bootstrap", fmt.Sprintf("setup %d %s", code, oneLine(body)))
		return time.Time{}, ""
	}

	c.localIP = "127.0.0.77"
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code != http.StatusOK {
		h.fail("global cap keeper", fmt.Sprintf("%d %s", code, oneLine(body)))
		return time.Time{}, ""
	}
	var keeper requestOpts
	_ = json.Unmarshal(body, &keeper)

	// Keeper occupies one anonymous slot. 47 more anonymous plus 16
	// authenticated ceremonies reach 64. The next request must be refused
	// without deleting the keeper.
	made := 0
	for host := 70; made < 47; host++ {
		c.localIP = fmt.Sprintf("127.0.0.%d", host)
		for n := 0; n < 8 && made < 47; n++ {
			code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
			if code != http.StatusOK {
				h.fail("global cap fill anonymous", fmt.Sprintf("ip %s n %d: %d %s", c.localIP, n, code, oneLine(body)))
				return time.Time{}, ""
			}
			made++
		}
	}
	c.localIP = "127.0.0.76"
	for i := 0; i < 16; i++ {
		code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, callOpt{})
		if code != http.StatusOK {
			h.fail("global cap fill step-up", fmt.Sprintf("%d: %d %s", i, code, oneLine(body)))
			return time.Time{}, ""
		}
	}
	filledAt := time.Now()
	c.localIP = "127.0.0.79"
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	h.reject("global cap 65th anonymous request", code, body, http.StatusTooManyRequests)
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, callOpt{})
	h.reject("global cap 65th authenticated request", code, body, http.StatusTooManyRequests)

	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": keeper.CeremonyID,
	}, callOpt{omitSession: true})
	ev := fmt.Sprintf("%d %s", code, oneLine(body))
	if code == http.StatusUnauthorized && !strings.Contains(string(body), "ceremony") {
		h.pass("global cap does not evict an existing ceremony", ev)
	} else {
		h.fail("global cap does not evict an existing ceremony", ev)
	}
	os.Setenv("CAP_KEEPER_CHECKED", "1")
	return filledAt, base
}

func (h *harness) capRecovered(base string, filledAt time.Time) {
	if base == "" || filledAt.IsZero() {
		return
	}
	wait := 5*time.Minute + 4*time.Second - time.Since(filledAt)
	if wait > 0 {
		h.t.Logf("waiting %s for global cap ceremonies to expire", wait.Round(time.Second))
		time.Sleep(wait)
	}
	c := newAPI(h.t, base, h.c.token)
	c.localIP = "127.0.0.80"
	if code, body, _ := c.call(http.MethodGet, "/api/v1/auth/me", nil, callOpt{}); code != http.StatusOK {
		h.fail("global cap recovery", fmt.Sprintf("me %d %s", code, oneLine(body)))
		return
	}
	code, body, _ := c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code == http.StatusOK {
		h.pass("global cap recovers after ceremonies expire", fmt.Sprintf("%d", code))
		return
	}
	h.fail("global cap recovers after ceremonies expire", fmt.Sprintf("%d %s", code, oneLine(body)))
}

func (h *harness) ceremonyCaps() {
	if h.blocked {
		return
	}
	h.floodDoesNotEvictOtherIP()
	h.spoofedForwardedFor()
	h.trustedForwardedFor()
	h.budgetsAreSeparate()
	h.floodMemory()
}

func (h *harness) floodDoesNotEvictOtherIP() {
	prev := h.c.localIP
	defer func() { h.c.localIP = prev }()

	h.c.localIP = "127.0.0.31"
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code != http.StatusOK {
		h.fail("owner ceremony before flood", fmt.Sprintf("%d %s", code, oneLine(body)))
		return
	}
	var owner requestOpts
	_ = json.Unmarshal(body, &owner)

	h.c.localIP = "127.0.0.32"
	okN, denyN := 0, 0
	for i := 0; i < 12; i++ {
		code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
		switch code {
		case http.StatusOK:
			okN++
		case http.StatusTooManyRequests:
			denyN++
			if !strings.Contains(string(body), "rate_limited") {
				h.fail("anonymous flood 429", oneLine(body))
			}
		default:
			h.fail("anonymous flood", fmt.Sprintf("%d %s", code, oneLine(body)))
			return
		}
	}
	if okN == 8 && denyN == 4 {
		h.pass("anonymous flood from one IP gets 429", fmt.Sprintf("ok=%d denied=%d", okN, denyN))
	} else {
		h.fail("anonymous flood from one IP gets 429", fmt.Sprintf("ok=%d denied=%d", okN, denyN))
	}

	h.c.localIP = "127.0.0.31"
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": owner.CeremonyID,
	}, callOpt{})
	ev := fmt.Sprintf("%d %s", code, oneLine(body))
	if code == http.StatusUnauthorized {
		h.pass("flood does not evict the other IP's ceremony", ev)
	} else {
		h.fail("flood does not evict the other IP's ceremony", ev)
	}
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code == http.StatusOK {
		h.pass("other IP can still open a login ceremony", fmt.Sprintf("%d", code))
	} else {
		h.fail("other IP can still open a login ceremony", fmt.Sprintf("%d %s", code, oneLine(body)))
	}
}

func (h *harness) spoofedForwardedFor() {
	prev := h.c.localIP
	defer func() { h.c.localIP = prev }()
	h.c.localIP = "127.0.0.33"
	okN := 0
	for i := 0; i < 8; i++ {
		code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: fmt.Sprintf("198.51.100.%d", i+1)})
		if code != http.StatusOK {
			h.fail("untrusted X-Forwarded-For ignored", fmt.Sprintf("%d %s", code, oneLine(body)))
			return
		}
		okN++
	}
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "198.51.100.250"})
	ev := fmt.Sprintf("accepted %d with rotating XFF, next %d %s", okN, code, oneLine(body))
	if code == http.StatusTooManyRequests {
		h.pass("spoofed X-Forwarded-For from an untrusted peer is ignored", ev)
	} else {
		h.fail("spoofed X-Forwarded-For from an untrusted peer is ignored", ev)
	}
}

func (h *harness) trustedForwardedFor() {
	base := os.Getenv("TRUSTED_API_URL")
	if base == "" {
		h.note("trusted proxy honors X-Forwarded-For", "SKIP", "TRUSTED_API_URL unset")
		return
	}
	c := newAPI(h.t, base, h.c.token)
	c.localIP = "127.0.0.1"
	if code, body, _ := c.call(http.MethodGet, "/api/v1/auth/me", nil, callOpt{}); code != http.StatusOK {
		h.fail("trusted proxy bootstrap", fmt.Sprintf("me %d %s", code, oneLine(body)))
		return
	}
	pk := newPasskey(h.t)
	code, body, _ := c.call(http.MethodPost, "/api/v1/auth/setup/options", map[string]any{}, callOpt{})
	if code != http.StatusOK {
		h.fail("trusted proxy bootstrap", fmt.Sprintf("options %d %s", code, oneLine(body)))
		return
	}
	var opts creationOpts
	_ = json.Unmarshal(body, &opts)
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": h.c.token,
		"display_name":    "Trusted",
		"ceremony_id":     opts.CeremonyID,
		"attestation":     pk.none(h.rpID, h.origin, opts.Challenge),
	}, callOpt{})
	if code != http.StatusCreated {
		h.fail("trusted proxy bootstrap", fmt.Sprintf("setup %d %s", code, oneLine(body)))
		return
	}
	for i := 0; i < 8; i++ {
		code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "203.0.113.10"})
		if code != http.StatusOK {
			h.fail("trusted X-Forwarded-For budget", fmt.Sprintf("%d %s", code, oneLine(body)))
			return
		}
	}
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "203.0.113.10"})
	if code != http.StatusTooManyRequests {
		h.fail("trusted X-Forwarded-For same client limited", fmt.Sprintf("%d %s", code, oneLine(body)))
	} else {
		h.pass("trusted proxy limits the forwarded client", fmt.Sprintf("%d", code))
	}
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "203.0.113.11"})
	if code == http.StatusOK {
		h.pass("trusted proxy honors a different X-Forwarded-For", fmt.Sprintf("%d", code))
	} else {
		h.fail("trusted proxy honors a different X-Forwarded-For", fmt.Sprintf("%d %s", code, oneLine(body)))
	}
}

func (h *harness) budgetsAreSeparate() {
	prev := h.c.localIP
	defer func() { h.c.localIP = prev }()

	h.c.localIP = "127.0.0.34"
	for i := 0; i < 8; i++ {
		code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
		if code != http.StatusOK {
			h.fail("exhaust anonymous budget", fmt.Sprintf("%d %s", code, oneLine(body)))
			return
		}
	}
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code != http.StatusTooManyRequests {
		h.fail("anonymous budget exhausted", fmt.Sprintf("%d %s", code, oneLine(body)))
		return
	}
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, callOpt{})
	if code != http.StatusOK {
		h.fail("step-up still allowed after anonymous flood", fmt.Sprintf("%d %s", code, oneLine(body)))
	} else {
		h.pass("step-up still allowed after anonymous flood", fmt.Sprintf("%d", code))
	}
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/register/options", map[string]any{}, callOpt{})
	if code != http.StatusOK {
		h.fail("register still allowed after anonymous flood", fmt.Sprintf("%d %s", code, oneLine(body)))
	} else {
		h.pass("register still allowed after anonymous flood", fmt.Sprintf("%d", code))
	}

	h.c.localIP = "127.0.0.35"
	okN := 0
	for i := 0; i < 20; i++ {
		code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": true}, callOpt{})
		if code == http.StatusTooManyRequests {
			break
		}
		if code != http.StatusOK {
			h.fail("exhaust authenticated budget", fmt.Sprintf("%d: %d %s", i, code, oneLine(body)))
			return
		}
		okN++
	}
	if okN == 0 || code != http.StatusTooManyRequests {
		h.fail("authenticated budget exhausted", fmt.Sprintf("ok=%d next %d %s", okN, code, oneLine(body)))
		return
	}
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code == http.StatusOK {
		h.pass("anonymous login still allowed after step-up budget is full", fmt.Sprintf("%d", code))
	} else {
		h.fail("anonymous login still allowed after step-up budget is full", fmt.Sprintf("%d %s", code, oneLine(body)))
	}
}

func (h *harness) floodMemory() {
	prev := h.c.localIP
	defer func() { h.c.localIP = prev }()
	h.c.localIP = "127.0.0.36"
	pid := os.Getenv("GEO_CORE_API_PID")
	before := vmRSS(pid)
	code, _, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	for n := 0; n < 20 && code == http.StatusOK; n++ {
		code, _, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	}
	if code != http.StatusTooManyRequests {
		h.fail("one-IP flood reaches 429", fmt.Sprintf("%d", code))
		return
	}
	for i := 0; i < 2000; i++ {
		code, _, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
		if code != http.StatusTooManyRequests {
			h.fail("sustained one-IP flood stays 429", fmt.Sprintf("i=%d %d", i, code))
			return
		}
	}
	mid := vmRSS(pid)
	for i := 0; i < 2000; i++ {
		code, _, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
		if code != http.StatusTooManyRequests {
			h.fail("sustained one-IP flood stays 429", fmt.Sprintf("second wave i=%d %d", i, code))
			return
		}
	}
	after := vmRSS(pid)
	ev := fmt.Sprintf("VmRSS %d -> %d -> %d kB across two rejected floods", before, mid, after)
	// Go keeps freed heap until the OS asks. A second flood of the same size
	// must not add another step; the limiter map itself is capped in unit tests.
	if before < 0 || after < 0 {
		h.note("one-IP flood memory", "SKIP", "GEO_CORE_API_PID unset or unreadable")
	} else if after-mid > 4*1024 {
		h.fail("one-IP flood memory stays bounded", ev)
	} else {
		h.pass("one-IP flood memory stays bounded", ev)
	}

	base := os.Getenv("TRUSTED_API_URL")
	tpid := os.Getenv("GEO_TRUSTED_API_PID")
	if base == "" || tpid == "" {
		h.note("unique forwarded-IP flood memory", "SKIP", "trusted server pid unset")
		return
	}
	c := newAPI(h.t, base, h.c.token)
	c.localIP = "127.0.0.1"
	_, _, _ = c.call(http.MethodGet, "/api/v1/auth/me", nil, callOpt{})
	before = vmRSS(tpid)
	denied := 0
	for i := 0; i < 4000; i++ {
		xff := fmt.Sprintf("198.51.%d.%d", (i/250)%256, i%250)
		if xff == "198.51.0.0" {
			xff = "198.51.0.1"
		}
		code, _, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: xff})
		if code == http.StatusTooManyRequests {
			denied++
		}
	}
	after = vmRSS(tpid)
	ev = fmt.Sprintf("denied=%d VmRSS %d -> %d kB", denied, before, after)
	// The outstanding cap stops new ceremonies. Rejected identities must not
	// keep a limiter entry, so the resident set stays near its baseline.
	if after-before > 8*1024 {
		h.fail("unique X-Forwarded-For flood does not grow the limiter", ev)
	} else {
		h.pass("unique X-Forwarded-For flood does not grow the limiter", ev+" (map bound also covered by TestCeremonyRateMapStaysBounded)")
	}
}

func vmRSS(pid string) int {
	if pid == "" {
		return -1
	}
	raw, err := os.ReadFile("/proc/" + pid + "/status")
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return -1
			}
			n, err := strconv.Atoi(fields[1])
			if err != nil {
				return -1
			}
			return n
		}
	}
	return -1
}
