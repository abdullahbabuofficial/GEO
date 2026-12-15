package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"
	"time"
)

// Nginx hop checks against a core-api whose GEO_TRUSTED_PROXY_HOSTS includes
// the proxy. Docker is not required; the test talks to whatever NGINX_URL and
// DIRECT_API_URL the harness started.
//
//	GEO_NGINX_LIVE=1 NGINX_URL=http://127.0.0.1:8888 DIRECT_API_URL=http://127.0.0.1:8091 \
//	  UNRESOLVED_API_URL=http://127.0.0.1:8092 MULTI_API_URL=http://127.0.0.1:8093 \
//	  GEO_OWNER_BOOTSTRAP_TOKEN=... go test ./tests/integration/ -run TestNginxProxyLive
func TestNginxProxyLive(t *testing.T) {
	if os.Getenv("GEO_NGINX_LIVE") == "" {
		t.Skip("GEO_NGINX_LIVE not set")
	}
	token := os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN")
	if token == "" {
		t.Fatal("token required")
	}
	origin := "http://127.0.0.1:8080"
	rpID := "localhost"
	h := &harness{t: t, origin: origin, rpID: rpID, c: newAPI(t, "http://127.0.0.1:8091", token)}

	direct := os.Getenv("DIRECT_API_URL")
	nginxURL := os.Getenv("NGINX_URL")
	if direct == "" || nginxURL == "" {
		t.Fatal("DIRECT_API_URL and NGINX_URL required")
	}

	// The first request starts the async lookup and does not wait for it.
	h.bootstrap(direct, "127.0.0.60", origin, rpID)
	warm := newAPI(t, nginxURL, token)
	warm.localIP = "127.0.0.21"
	_, _, _ = warm.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	time.Sleep(400 * time.Millisecond)

	h.separateBudgetsThroughNginx(nginxURL, token)
	h.spoofedChainThroughNginx(nginxURL, token)
	h.directBypassIgnoresXFF(direct, token)
	h.unresolvedHostFailsClosed(os.Getenv("UNRESOLVED_API_URL"), token, origin, rpID)
	h.severalAddressesDoNotTrustEveryone(os.Getenv("MULTI_API_URL"), token, origin, rpID)
	h.flush()
}

func (h *harness) bootstrap(base, ip, origin, rpID string) {
	c := newAPI(h.t, base, h.c.token)
	c.localIP = ip
	code, body, _ := c.call(http.MethodGet, "/api/v1/auth/me", nil, callOpt{})
	if code != http.StatusOK {
		h.t.Fatalf("me %s: %d %s", base, code, body)
	}
	pk := newPasskey(h.t)
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/setup/options", map[string]any{"display_name": "Nginx"}, callOpt{})
	if code != http.StatusOK {
		h.t.Fatalf("setup options %s: %d %s", base, code, body)
	}
	var opts creationOpts
	if err := json.Unmarshal(body, &opts); err != nil {
		h.t.Fatal(err)
	}
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": h.c.token,
		"display_name":    "Nginx",
		"ceremony_id":     opts.CeremonyID,
		"attestation":     pk.none(rpID, origin, opts.Challenge),
	}, callOpt{})
	if code != http.StatusCreated {
		h.t.Fatalf("setup %s: %d %s", base, code, body)
	}
}

func (h *harness) separateBudgetsThroughNginx(nginxURL, token string) {
	a := newAPI(h.t, nginxURL, token)
	a.localIP = "127.0.0.22"
	b := newAPI(h.t, nginxURL, token)
	b.localIP = "127.0.0.23"
	okA := 0
	for i := 0; i < 8; i++ {
		code, body, _ := a.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
		if code != http.StatusOK {
			h.fail("nginx client A budget", fmt.Sprintf("%d %s", code, oneLine(body)))
			return
		}
		okA++
	}
	code, body, _ := a.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code != http.StatusTooManyRequests {
		h.fail("nginx client A limited", fmt.Sprintf("%d %s", code, oneLine(body)))
		return
	}
	code, body, _ = b.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	if code == http.StatusOK {
		h.pass("nginx gives two client IPs separate budgets", fmt.Sprintf("A ok=%d then 429; B %d", okA, code))
	} else {
		h.fail("nginx gives two client IPs separate budgets", fmt.Sprintf("B %d %s", code, oneLine(body)))
	}
}

func (h *harness) spoofedChainThroughNginx(nginxURL, token string) {
	c := newAPI(h.t, nginxURL, token)
	c.localIP = "127.0.0.24"
	okN := 0
	for i := 0; i < 8; i++ {
		code, body, _ := c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{
			xff: fmt.Sprintf("198.51.100.%d", i+1),
		})
		if code != http.StatusOK {
			h.fail("nginx appends the real client after a spoofed XFF", fmt.Sprintf("%d %s", code, oneLine(body)))
			return
		}
		okN++
	}
	code, body, _ := c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "198.51.100.200"})
	other := newAPI(h.t, nginxURL, token)
	other.localIP = "127.0.0.25"
	codeB, _, _ := other.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "198.51.100.200"})
	ev := fmt.Sprintf("same peer ok=%d then %d %s; other peer %d", okN, code, oneLine(body), codeB)
	if code == http.StatusTooManyRequests && codeB == http.StatusOK {
		h.pass("nginx trusts only its appended hop, not the spoofed leftmost XFF", ev)
	} else {
		h.fail("nginx trusts only its appended hop, not the spoofed leftmost XFF", ev)
	}
}

func (h *harness) directBypassIgnoresXFF(direct, token string) {
	c := newAPI(h.t, direct, token)
	c.localIP = "127.0.0.50"
	okN := 0
	var code int
	var body []byte
	for i := 0; i < 8; i++ {
		code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{
			xff: fmt.Sprintf("203.0.113.%d", i+1),
		})
		if code != http.StatusOK {
			h.fail("direct peer budget", fmt.Sprintf("%d %s", code, oneLine(body)))
			return
		}
		okN++
	}
	code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "203.0.113.250"})
	ev := fmt.Sprintf("ok=%d next %d %s", okN, code, oneLine(body))
	if code == http.StatusTooManyRequests {
		h.pass("direct core-api ignores spoofed XFF and limits the peer", ev)
	} else {
		h.fail("direct core-api ignores spoofed XFF and limits the peer", ev)
	}
}

func (h *harness) unresolvedHostFailsClosed(base, token, origin, rpID string) {
	if base == "" {
		h.note("unresolved proxy host fails closed", "SKIP", "UNRESOLVED_API_URL unset")
		return
	}
	h.bootstrap(base, "127.0.0.61", origin, rpID)
	c := newAPI(h.t, base, token)
	c.localIP = "127.0.0.51"
	_, _, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "198.51.100.1"})
	time.Sleep(400 * time.Millisecond)
	okN := 0
	var code int
	var body []byte
	for i := 0; i < 9; i++ {
		code, body, _ = c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{
			xff: fmt.Sprintf("198.51.100.%d", i+10),
		})
		if code == http.StatusOK {
			okN++
		}
	}
	ev := fmt.Sprintf("ok=%d last %d %s", okN, code, oneLine(body))
	if code == http.StatusTooManyRequests && okN <= 8 {
		h.pass("unresolved nginx host does not honor XFF", ev)
	} else {
		h.fail("unresolved nginx host does not honor XFF", ev)
	}
}

func (h *harness) severalAddressesDoNotTrustEveryone(base, token, origin, rpID string) {
	if base == "" {
		h.note("several proxy addresses do not trust everyone", "SKIP", "MULTI_API_URL unset")
		return
	}
	h.bootstrap(base, "10.8.8.8", origin, rpID)
	outsider := newAPI(h.t, base, token)
	outsider.localIP = "10.9.9.9"
	_, _, _ = outsider.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{})
	time.Sleep(400 * time.Millisecond)
	okN := 0
	var code int
	var body []byte
	for i := 0; i < 9; i++ {
		code, body, _ = outsider.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{
			xff: fmt.Sprintf("203.0.113.%d", i+1),
		})
		if code == http.StatusOK {
			okN++
		}
	}
	ev := fmt.Sprintf("unlisted peer ok=%d last %d %s", okN, code, oneLine(body))
	if code != http.StatusTooManyRequests {
		h.fail("several resolved addresses do not trust everyone", ev)
		return
	}
	// A resolved address is a proxy hop. Its XFF client is not the outsider.
	proxy := newAPI(h.t, base, token)
	proxy.localIP = "10.8.8.8"
	code, body, _ = proxy.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{}, callOpt{xff: "203.0.113.80"})
	if code == http.StatusOK {
		h.pass("several resolved addresses trust only those addresses", ev+fmt.Sprintf("; resolved hop %d", code))
	} else {
		h.fail("resolved address was not treated as the proxy hop", fmt.Sprintf("%s; hop %d %s", ev, code, oneLine(body)))
	}
}
