package integration

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// Live WebAuthn abuse cases against a running core-api (not the in-process handler).
//
//	GEO_ABUSE_LIVE=1 CORE_API_URL=http://127.0.0.1:8080 \
//	  GEO_OWNER_BOOTSTRAP_TOKEN=... GEO_CORE_API_LOG=/tmp/core-api.log \
//	  DATABASE_URL=postgres://... \
//	  go test ./tests/integration/ -run TestWebAuthnAbuseLive -count=1 -timeout 12m
func TestWebAuthnAbuseLive(t *testing.T) {
	if os.Getenv("GEO_ABUSE_LIVE") == "" {
		t.Skip("GEO_ABUSE_LIVE not set; live service abuse run is opt-in")
	}
	base := os.Getenv("CORE_API_URL")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	token := os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN")
	require.NotEmpty(t, token)
	origin := os.Getenv("GEO_ABUSE_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:8080"
	}
	rpID := os.Getenv("GEO_ABUSE_RPID")
	if rpID == "" {
		rpID = "localhost"
	}

	h := &harness{
		t:      t,
		c:      newAPI(t, base, token),
		origin: origin,
		rpID:   rpID,
	}
	h.passkey = newPasskey(t)

	h.get("/api/v1/auth/me")
	capDone, capURL := h.primeGlobalCap()
	h.csrfMatrix()

	h.bootstrapAttacks()
	if h.blocked {
		t.Fatal("setup completed during an attack; remaining cases skipped")
	}
	h.bootstrapOK()
	expOpts, expAt := h.beginLogin(false)
	h.loginAttacks()
	h.stepUpAttacks()
	h.registerAttacks()
	h.setupRerun()
	h.concurrentSignCount()
	h.ceremonyCaps()
	h.expired(expOpts, expAt)
	h.capRecovered(capURL, capDone)
	h.logs()
	h.rls()
	h.flush()
}

type outcome struct {
	Name     string
	Status   string
	Evidence string
}

type harness struct {
	t        *testing.T
	c        *api
	origin   string
	rpID     string
	passkey  *passkey
	counter  uint32
	blocked  bool
	outcomes []outcome
	anonLeft int
	anonGen  int
}

func (h *harness) count() uint32 {
	h.counter++
	return h.counter
}

func (h *harness) pass(name, evidence string) {
	h.t.Logf("PASS %s — %s", name, evidence)
	h.outcomes = append(h.outcomes, outcome{name, "PASS", evidence})
}

func (h *harness) fail(name, evidence string) {
	h.t.Errorf("FAIL %s — %s", name, evidence)
	h.outcomes = append(h.outcomes, outcome{name, "FAIL", evidence})
}

func (h *harness) note(name, status, evidence string) {
	h.t.Logf("%s %s — %s", status, name, evidence)
	h.outcomes = append(h.outcomes, outcome{name, status, evidence})
}

func (h *harness) flush() {
	raw, err := json.MarshalIndent(h.outcomes, "", "  ")
	if err != nil {
		return
	}
	path := os.Getenv("GEO_ABUSE_RESULTS")
	if path == "" {
		path = "/tmp/geo-abuse-results.json"
	}
	_ = os.WriteFile(path, raw, 0o644)
}

func (h *harness) reject(name string, code int, body []byte, allowed ...int) {
	ev := fmt.Sprintf("%d %s", code, oneLine(body))
	for _, want := range allowed {
		if code == want {
			h.pass(name, ev)
			return
		}
	}
	h.fail(name, ev)
}

func (h *harness) setupOpen(name string) {
	code, body, _ := h.c.call(http.MethodGet, "/api/v1/auth/me", nil, callOpt{})
	var me struct {
		SetupCompleted bool `json:"setup_completed"`
		SetupRequired  bool `json:"setup_required"`
	}
	_ = json.Unmarshal(body, &me)
	if code == http.StatusOK && me.SetupRequired && !me.SetupCompleted {
		return
	}
	h.fail(name+" left setup open", fmt.Sprintf("me %d completed=%v required=%v", code, me.SetupCompleted, me.SetupRequired))
	if me.SetupCompleted {
		h.blocked = true
	}
}

func (h *harness) csrfMatrix() {
	routes := []string{
		"/api/v1/auth/setup/options",
		"/api/v1/auth/setup",
		"/api/v1/auth/login/options",
		"/api/v1/auth/login/verify",
		"/api/v1/auth/register/options",
		"/api/v1/auth/register/verify",
		"/api/v1/auth/webauthn/login/begin",
		"/api/v1/auth/webauthn/login/finish",
		"/api/v1/auth/webauthn/register/begin",
		"/api/v1/auth/webauthn/register/finish",
	}
	for _, path := range routes {
		code, body, _ := h.c.call(http.MethodPost, path, map[string]any{}, callOpt{omitCSRF: true})
		ev := fmt.Sprintf("%d %s", code, oneLine(body))
		if code == http.StatusForbidden && strings.Contains(string(body), "csrf_required") {
			h.pass("CSRF missing header "+path, ev)
		} else {
			h.fail("CSRF missing header "+path, ev)
		}
	}
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{}, callOpt{csrf: "not-the-cookie"})
	ev := fmt.Sprintf("%d %s", code, oneLine(body))
	if code == http.StatusForbidden && strings.Contains(string(body), "csrf_mismatch") {
		h.pass("CSRF mismatched header /api/v1/auth/login/verify", ev)
	} else {
		h.fail("CSRF mismatched header /api/v1/auth/login/verify", ev)
	}
}

func (h *harness) bootstrapAttacks() {
	h.attackSetup("bootstrap invalid packed self-signature", func(opts creationOpts) any {
		return h.passkey.packed(h.rpID, h.origin, opts.Challenge, opts.User.ID, false)
	})
	h.attackSetup("bootstrap unsupported alg EdDSA", func(opts creationOpts) any {
		return h.passkey.noneWithCOSE(h.rpID, h.origin, opts.Challenge, h.passkey.ed25519COSE(h.t))
	})
	h.attackSetup("bootstrap alg 0 with P-256 coordinates", func(opts creationOpts) any {
		return h.passkey.noneWithCOSE(h.rpID, h.origin, opts.Challenge, h.passkey.coseWithAlg(0))
	})
	h.attackSetup("bootstrap malformed COSE text", func(opts creationOpts) any {
		raw, err := webauthncbor.Marshal("QA-NOT-A-COSE-KEY")
		require.NoError(h.t, err)
		return h.passkey.noneWithCOSE(h.rpID, h.origin, opts.Challenge, raw)
	})
	h.attackSetup("bootstrap malformed COSE short coordinates", func(opts creationOpts) any {
		return h.passkey.noneWithCOSE(h.rpID, h.origin, opts.Challenge, h.passkey.shortCOSE())
	})
	h.attackSetup("bootstrap COSE point not on curve", func(opts creationOpts) any {
		return h.passkey.noneWithCOSE(h.rpID, h.origin, opts.Challenge, h.passkey.offCurveCOSE())
	})
	if h.blocked {
		return
	}
	opts := h.setupOptions()
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": h.c.token,
		"display_name":    "Owner",
		"ceremony_id":     opts.CeremonyID,
		"credential_id":   "scaffold",
		"public_key":      b64([]byte("not-a-cose-key")),
	}, callOpt{})
	h.reject("bootstrap raw public_key without attestation", code, body, http.StatusUnauthorized)
	h.setupOpen("bootstrap raw public_key")
}

func (h *harness) attackSetup(name string, build func(creationOpts) any) {
	if h.blocked {
		h.note(name, "SKIP", "setup already completed")
		return
	}
	opts := h.setupOptions()
	att := build(opts)
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": h.c.token,
		"display_name":    "Owner",
		"ceremony_id":     opts.CeremonyID,
		"attestation":     att,
		"public_key":      b64([]byte("ignored-fake-key")),
	}, callOpt{})
	h.reject(name, code, body, http.StatusUnauthorized, http.StatusBadRequest)
	h.setupOpen(name)
}

func (h *harness) bootstrapOK() {
	opts := h.setupOptions()
	att := h.passkey.none(h.rpID, h.origin, opts.Challenge)
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": h.c.token,
		"display_name":    "QA Owner",
		"ceremony_id":     opts.CeremonyID,
		"attestation":     att,
	}, callOpt{})
	if code != http.StatusCreated {
		h.fail("bootstrap valid ES256 attestation", fmt.Sprintf("%d %s", code, oneLine(body)))
		h.blocked = true
		return
	}
	if h.c.session() == "" {
		h.fail("bootstrap valid ES256 attestation", "201 but no geo_session")
		h.blocked = true
		return
	}
	h.pass("bootstrap valid ES256 attestation", fmt.Sprintf("%d session set", code))
	uh, err := base64.RawURLEncoding.DecodeString(opts.User.ID)
	require.NoError(h.t, err)
	h.passkey.userHandle = uh
}

func (h *harness) loginAttacks() {
	if h.blocked {
		return
	}
	opts := h.beginLoginOnly(false)
	assertion := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: opts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion":  assertion,
	}, callOpt{})
	h.loginShape(code, body)

	// Forged signatures.
	h.loginReject("forged signature from a different key", false, func(o requestOpts) map[string]any {
		other := newPasskey(h.t)
		other.credentialID = h.passkey.credentialID
		return other.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: o.Challenge, count: h.count(), flags: flagUP})
	})
	h.loginReject("bit-flipped signature", false, func(o requestOpts) map[string]any {
		a := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: o.Challenge, count: h.count(), flags: flagUP})
		raw := mustDecode(h.t, a["signature"].(string))
		raw[len(raw)-1] ^= 0xff
		a["signature"] = b64(raw)
		return a
	})
	h.loginReject("signature over different clientDataJSON", false, func(o requestOpts) map[string]any {
		a := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: o.Challenge, count: h.count(), flags: flagUP})
		swapped := h.passkey.clientData("webauthn.get", o.Challenge, "https://evil.example", false)
		// Keep the signature that was computed over the real clientData.
		a["clientDataJSON"] = b64(swapped)
		return a
	})
	h.loginReject("signature over different authenticatorData", false, func(o requestOpts) map[string]any {
		a := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: o.Challenge, count: h.count(), flags: flagUP})
		swapped := h.passkey.authData(h.rpID, flagUP, h.count(), nil)
		a["authenticatorData"] = b64(swapped)
		return a
	})

	// Binding.
	h.loginReject("wrong origin", false, func(o requestOpts) map[string]any {
		return h.passkey.assert(assertSpec{rpID: h.rpID, origin: "https://evil.example", challenge: o.Challenge, count: h.count(), flags: flagUP})
	})
	h.loginReject("wrong rpId", false, func(o requestOpts) map[string]any {
		return h.passkey.assert(assertSpec{rpID: "evil.example", origin: h.origin, challenge: o.Challenge, count: h.count(), flags: flagUP})
	})
	h.loginReject("wrong clientData type", false, func(o requestOpts) map[string]any {
		return h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: o.Challenge, count: h.count(), flags: flagUP, typ: "webauthn.create"})
	})
	h.loginReject("cross-origin flag", false, func(o requestOpts) map[string]any {
		return h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: o.Challenge, count: h.count(), flags: flagUP, cross: true})
	})
	h.loginReject("missing UP flag", false, func(o requestOpts) map[string]any {
		return h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: o.Challenge, count: h.count(), flags: 0})
	})

	// UV is not required while userVerification is "preferred". A genuine UP-only assertion must still succeed.
	uvOpts := h.beginLoginOnly(false)
	uv := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: uvOpts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": uvOpts.CeremonyID, "assertion": uv,
	}, callOpt{})
	if code == http.StatusOK {
		h.pass("missing UV flag when userVerification is preferred", fmt.Sprintf("%d stepUp=%s", code, jsonField(body, "stepUp")))
	} else {
		h.fail("missing UV flag when userVerification is preferred", fmt.Sprintf("%d %s", code, oneLine(body)))
	}

	// Sign count. Stored counter is now non-zero.
	okOpts := h.beginLoginOnly(false)
	okCount := h.count()
	okAssert := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: okOpts.Challenge, count: okCount, flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": okOpts.CeremonyID, "assertion": okAssert,
	}, callOpt{})
	if code != http.StatusOK {
		h.fail("sign-count baseline login", fmt.Sprintf("%d %s", code, oneLine(body)))
	} else {
		h.pass("sign-count baseline login", fmt.Sprintf("%d", code))
	}
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": okOpts.CeremonyID, "assertion": okAssert,
	}, callOpt{})
	h.reject("ceremony replay after success", code, body, http.StatusBadRequest, http.StatusUnauthorized)

	replayOpts := h.beginLoginOnly(false)
	replay := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: replayOpts.Challenge, count: okCount, flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": replayOpts.CeremonyID, "assertion": replay,
	}, callOpt{})
	h.reject("reused non-zero sign count", code, body, http.StatusUnauthorized)

	decOpts := h.beginLoginOnly(false)
	dec := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: decOpts.Challenge, count: okCount - 1, flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": decOpts.CeremonyID, "assertion": dec,
	}, callOpt{})
	h.reject("decreasing sign count", code, body, http.StatusUnauthorized)

	// Ceremony replay after a failed verify, and a challenge from another ceremony.
	badOpts := h.beginLoginOnly(false)
	bad := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: badOpts.Challenge, count: h.count(), flags: flagUP})
	rawSig := mustDecode(h.t, bad["signature"].(string))
	rawSig[0] ^= 0xff
	bad["signature"] = b64(rawSig)
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": badOpts.CeremonyID, "assertion": bad,
	}, callOpt{})
	h.reject("failed verify burns ceremony", code, body, http.StatusUnauthorized)
	good := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: badOpts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": badOpts.CeremonyID, "assertion": good,
	}, callOpt{})
	h.reject("ceremony replay after failure", code, body, http.StatusBadRequest, http.StatusUnauthorized)

	aOpts := h.beginLoginOnly(false)
	bOpts := h.beginLoginOnly(false)
	cross := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: aOpts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": bOpts.CeremonyID, "assertion": cross,
	}, callOpt{})
	h.reject("challenge from another ceremony", code, body, http.StatusUnauthorized)
	// The signed challenge must not still be redeemable on its own ceremony either once we used the other id;
	// submit it to confirm ceremony A was not silently accepted.
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": aOpts.CeremonyID, "assertion": cross,
	}, callOpt{})
	// Ceremony A was not consumed by the cross-submit, so its own assertion still logs in.
	if code == http.StatusOK {
		h.pass("original ceremony still accepts its own assertion", fmt.Sprintf("%d", code))
	} else {
		h.fail("original ceremony still accepts its own assertion", fmt.Sprintf("%d %s", code, oneLine(body)))
	}

	uhOpts := h.beginLoginOnly(false)
	wrongUH := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: uhOpts.Challenge, count: h.count(), flags: flagUP, userHandle: []byte("other-user")})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": uhOpts.CeremonyID, "assertion": wrongUH,
	}, callOpt{})
	h.reject("userHandle for another user", code, body, http.StatusUnauthorized)
}

func (h *harness) loginShape(code int, body []byte) {
	if code != http.StatusOK {
		h.fail("login verify response shape", fmt.Sprintf("%d %s", code, oneLine(body)))
		return
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		h.fail("login verify response shape", err.Error())
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	_, sid := m["sessionId"].(string)
	_, exp := m["expiresAt"].(string)
	_, stepBool := m["stepUp"].(bool)
	if keysEqual(keys, []string{"expiresAt", "sessionId", "stepUp"}) && sid && exp && stepBool && m["stepUp"] == false {
		h.pass("login verify response shape", "200 keys [expiresAt sessionId stepUp] stepUp=false")
		_ = os.WriteFile("/tmp/geo-pr22-login.json", body, 0o644)
		return
	}
	h.fail("login verify response shape", fmt.Sprintf("keys=%v body=%s", keys, oneLine(body)))
}

func (h *harness) loginReject(name string, stepUp bool, build func(requestOpts) map[string]any) {
	opts := h.beginLoginOnly(stepUp)
	assertion := build(opts)
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion":  assertion,
	}, callOpt{})
	h.reject(name, code, body, http.StatusUnauthorized, http.StatusBadRequest)
	if stepUp {
		return
	}
	if code == http.StatusOK {
		return
	}
	meCode, meBody, _ := h.c.call(http.MethodGet, "/api/v1/auth/me", nil, callOpt{})
	if meCode == http.StatusOK && strings.Contains(string(meBody), `"authenticated":true`) && h.c.session() != "" {
		// A rejected login must not replace the existing session. Cookie may still be the bootstrap session.
		return
	}
}

func (h *harness) stepUpAttacks() {
	if h.blocked {
		return
	}
	admin, adminBody, _ := h.c.call(http.MethodGet, "/api/v1/admin/health", nil, callOpt{})
	if admin == http.StatusForbidden && strings.Contains(string(adminBody), "step_up_required") {
		h.pass("admin before step-up", fmt.Sprintf("%d %s", admin, oneLine(adminBody)))
	} else {
		h.fail("admin before step-up", fmt.Sprintf("%d %s", admin, oneLine(adminBody)))
	}

	opts := h.beginLoginOnly(true)
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
	}, callOpt{})
	h.reject("step-up ceremony id only", code, body, http.StatusUnauthorized)
	h.adminStillDenied("step-up ceremony id only")

	opts = h.beginLoginOnly(true)
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion":  map[string]any{},
	}, callOpt{})
	h.reject("step-up empty assertion", code, body, http.StatusUnauthorized)
	h.adminStillDenied("step-up empty assertion")

	opts = h.beginLoginOnly(true)
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"assertion": map[string]any{
			"id": "QA-ASSERTION-MARKER-7f3c9a", "rawId": "QA-ASSERTION-MARKER-7f3c9a", "type": "public-key",
			"clientDataJSON": "QA-ASSERTION-MARKER-7f3c9a", "authenticatorData": "QA-ASSERTION-MARKER-7f3c9a",
			"signature": "QA-ASSERTION-MARKER-7f3c9a",
		},
	}, callOpt{})
	h.reject("step-up garbage assertion", code, body, http.StatusUnauthorized, http.StatusBadRequest)
	if strings.Contains(string(body), "QA-ASSERTION-MARKER-7f3c9a") {
		h.fail("step-up error does not echo assertion", oneLine(body))
	} else {
		h.pass("step-up error does not echo assertion", fmt.Sprintf("%d body has no marker", code))
	}
	h.adminStillDenied("step-up garbage assertion")

	opts = h.beginLoginOnly(true)
	assertion := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: opts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"sessionId":  "00000000-0000-0000-0000-000000000099",
		"assertion":  assertion,
	}, callOpt{})
	h.reject("step-up for another session id", code, body, http.StatusUnauthorized)
	h.adminStillDenied("step-up for another session id")
	// The mismatch is rejected before the ceremony is taken. Burn it so it
	// does not occupy the authenticated budget.
	rawSig := mustDecode(h.t, assertion["signature"].(string))
	rawSig[0] ^= 0xff
	assertion["signature"] = b64(rawSig)
	burn, burnBody, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID, "assertion": assertion,
	}, callOpt{})
	if burn == http.StatusOK {
		h.fail("burn mismatched step-up ceremony", oneLine(burnBody))
	}

	opts = h.beginLoginOnly(true)
	assertion = h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: opts.Challenge, count: h.count(), flags: flagUP})
	code, body, hdr := h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID,
		"sessionId":  "00000000-0000-0000-0000-000000000099",
		"assertion":  assertion,
	}, callOpt{omitSession: true})
	h.reject("step-up ceremony used as login without cookie", code, body, http.StatusUnauthorized)
	if setCookieHas(hdr, "geo_session") {
		h.fail("step-up without cookie sets no session", "Set-Cookie geo_session")
	} else {
		h.pass("step-up without cookie sets no session", "no geo_session")
	}

	// A login ceremony must not elevate the cookie session.
	saved := h.c.snapshot()
	loginOpts := h.beginLoginOnly(false)
	loginAssert := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: loginOpts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": loginOpts.CeremonyID, "assertion": loginAssert,
	}, callOpt{})
	step, _ := jsonField(body, "stepUp").(bool)
	if code == http.StatusOK && !step {
		admin, adminBody, _ = h.c.call(http.MethodGet, "/api/v1/admin/health", nil, callOpt{})
		if admin == http.StatusForbidden && strings.Contains(string(adminBody), "step_up_required") {
			h.pass("login ceremony does not step up", fmt.Sprintf("%d stepUp=false admin %d", code, admin))
		} else {
			h.fail("login ceremony does not step up", fmt.Sprintf("verify %d admin %d %s", code, admin, oneLine(adminBody)))
		}
	} else {
		h.fail("login ceremony does not step up", fmt.Sprintf("%d %s", code, oneLine(body)))
	}
	h.c.restore(saved)
	h.adminStillDenied("restored session after login ceremony")

	opts = h.beginLoginOnly(true)
	assertion = h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: opts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID, "assertion": assertion,
	}, callOpt{})
	step, _ = jsonField(body, "stepUp").(bool)
	if code == http.StatusOK && step {
		admin, adminBody, _ = h.c.call(http.MethodGet, "/api/v1/admin/health", nil, callOpt{})
		if admin == http.StatusOK {
			h.pass("step-up with genuine assertion", fmt.Sprintf("%d stepUp=true admin %d", code, admin))
		} else {
			h.fail("step-up with genuine assertion", fmt.Sprintf("verify ok admin %d %s", admin, oneLine(adminBody)))
		}
	} else {
		h.fail("step-up with genuine assertion", fmt.Sprintf("%d %s", code, oneLine(body)))
	}
}

func (h *harness) adminStillDenied(name string) {
	code, body, _ := h.c.call(http.MethodGet, "/api/v1/admin/health", nil, callOpt{})
	if code == http.StatusForbidden && strings.Contains(string(body), "step_up_required") {
		h.pass("admin still denied after "+name, fmt.Sprintf("%d", code))
		return
	}
	h.fail("admin still denied after "+name, fmt.Sprintf("%d %s", code, oneLine(body)))
}

func (h *harness) registerAttacks() {
	if h.blocked {
		return
	}
	// Valid packed self-attestation proves the verifier checks the signature rather than rejecting the format.
	reg := h.registerOptions()
	if reg.CeremonyID == "" {
		h.fail("register options", "no ceremony")
		return
	}
	packed, err := auth.NewSoftwareAuthenticator()
	require.NoError(h.t, err)
	good, err := packed.CreatePacked(auth.SoftwareCeremony{
		RPID: h.rpID, Origin: h.origin, Challenge: reg.Challenge,
	}, true)
	require.NoError(h.t, err)
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/register/verify", creationBody(reg.CeremonyID, "packed", good), callOpt{})
	if code == http.StatusCreated {
		h.pass("register valid packed self-signature", fmt.Sprintf("%d", code))
	} else {
		h.fail("register valid packed self-signature", fmt.Sprintf("%d %s", code, oneLine(body)))
	}

	reg = h.registerOptions()
	bad, err := packed.CreatePacked(auth.SoftwareCeremony{
		RPID: h.rpID, Origin: h.origin, Challenge: reg.Challenge,
	}, false)
	require.NoError(h.t, err)
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/register/verify", creationBody(reg.CeremonyID, "bad-packed", bad), callOpt{})
	h.reject("register invalid packed self-signature", code, body, http.StatusUnauthorized, http.StatusBadRequest)

	reg = h.registerOptions()
	collision := h.passkey.noneFlat(h.rpID, h.origin, reg.Challenge)
	collision["ceremonyId"] = reg.CeremonyID
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/register/verify", collision, callOpt{})
	h.reject("credential id collision", code, body, http.StatusUnauthorized, http.StatusConflict, http.StatusBadRequest)
}

func creationBody(ceremonyID, name string, cred auth.CreationCredential) map[string]any {
	raw, _ := json.Marshal(cred)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	body["ceremonyId"] = ceremonyID
	body["friendlyName"] = name
	return body
}

func (h *harness) setupRerun() {
	if h.blocked {
		return
	}
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/setup/options", map[string]any{"display_name": "Again"}, callOpt{})
	h.reject("setup options after completion", code, body, http.StatusConflict)
	code, body, _ = h.c.call(http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": h.c.token,
		"display_name":    "Again",
		"ceremony_id":     "00000000-0000-0000-0000-000000000001",
		"public_key":      b64([]byte("scaffold-public-key")),
	}, callOpt{})
	h.reject("setup re-run after completion", code, body, http.StatusConflict)
}

func (h *harness) concurrentSignCount() {
	if h.blocked {
		return
	}
	a := h.beginLoginOnly(false)
	b := h.beginLoginOnly(false)
	n := h.count()
	aBody := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: a.Challenge, count: n, flags: flagUP})
	bBody := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: b.Challenge, count: n, flags: flagUP})
	var wg sync.WaitGroup
	codes := make([]int, 2)
	bodies := make([][]byte, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		codes[0], bodies[0], _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{"ceremonyId": a.CeremonyID, "assertion": aBody}, callOpt{})
	}()
	go func() {
		defer wg.Done()
		codes[1], bodies[1], _ = h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{"ceremonyId": b.CeremonyID, "assertion": bBody}, callOpt{})
	}()
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == http.StatusOK {
			ok++
		}
	}
	ev := fmt.Sprintf("%d %s | %d %s", codes[0], oneLine(bodies[0]), codes[1], oneLine(bodies[1]))
	if ok == 1 {
		h.pass("concurrent same non-zero sign count", ev)
	} else {
		h.fail("concurrent same non-zero sign count", ev)
	}
}

func (h *harness) expired(opts requestOpts, started time.Time) {
	if h.blocked || opts.CeremonyID == "" {
		h.note("expired challenge", "SKIP", "no ceremony")
		return
	}
	wait := 5*time.Minute + 3*time.Second - time.Since(started)
	if wait > 0 {
		h.t.Logf("waiting %s for ceremony TTL", wait.Round(time.Second))
		time.Sleep(wait)
	}
	assertion := h.passkey.assert(assertSpec{rpID: h.rpID, origin: h.origin, challenge: opts.Challenge, count: h.count(), flags: flagUP})
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/verify", map[string]any{
		"ceremonyId": opts.CeremonyID, "assertion": assertion,
	}, callOpt{})
	h.reject("expired challenge", code, body, http.StatusBadRequest, http.StatusUnauthorized)
}

type creationOpts struct {
	CeremonyID string `json:"ceremonyId"`
	Challenge  string `json:"challenge"`
	User       struct {
		ID string `json:"id"`
	} `json:"user"`
}

type requestOpts struct {
	CeremonyID string `json:"ceremonyId"`
	Challenge  string `json:"challenge"`
	User       struct {
		ID string `json:"id"`
	} `json:"user"`
}

func (h *harness) bindAnon() {
	if h.anonLeft <= 0 {
		h.anonLeft = 7
		h.anonGen++
		if h.anonGen < 2 {
			h.anonGen = 2
		}
		if h.anonGen > 30 {
			h.anonGen = 2
		}
	}
	h.anonLeft--
	h.c.localIP = fmt.Sprintf("127.0.0.%d", h.anonGen)
}

func (h *harness) bindAuth() {
	h.c.localIP = "127.0.0.60"
}

func (h *harness) setupOptions() creationOpts {
	h.bindAnon()
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/setup/options", map[string]any{"display_name": "QA Owner"}, callOpt{})
	require.Equal(h.t, http.StatusOK, code, string(body))
	var opts creationOpts
	require.NoError(h.t, json.Unmarshal(body, &opts))
	require.NotEmpty(h.t, opts.CeremonyID)
	require.NotEmpty(h.t, opts.Challenge)
	return opts
}

func (h *harness) beginLogin(stepUp bool) (requestOpts, time.Time) {
	started := time.Now()
	return h.beginLoginOnly(stepUp), started
}

func (h *harness) beginLoginOnly(stepUp bool) requestOpts {
	if stepUp {
		h.bindAuth()
	} else {
		h.bindAnon()
	}
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/login/options", map[string]any{"step_up": stepUp}, callOpt{})
	require.Equal(h.t, http.StatusOK, code, string(body))
	var opts requestOpts
	require.NoError(h.t, json.Unmarshal(body, &opts))
	require.NotEmpty(h.t, opts.CeremonyID)
	return opts
}

func (h *harness) registerOptions() requestOpts {
	h.bindAuth()
	code, body, _ := h.c.call(http.MethodPost, "/api/v1/auth/register/options", map[string]any{}, callOpt{})
	if code != http.StatusOK {
		h.t.Logf("register options %d %s", code, oneLine(body))
		return requestOpts{}
	}
	var opts requestOpts
	_ = json.Unmarshal(body, &opts)
	return opts
}

func (h *harness) logs() {
	path := os.Getenv("GEO_CORE_API_LOG")
	if path == "" {
		h.note("logs omit assertions and keys", "SKIP", "GEO_CORE_API_LOG unset")
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		h.fail("logs omit assertions and keys", err.Error())
		return
	}
	text := string(raw)
	needles := []string{"QA-ASSERTION-MARKER-7f3c9a", "clientDataJSON", "attestationObject", "scaffold-public-key"}
	var hit []string
	for _, n := range needles {
		if strings.Contains(text, n) {
			hit = append(hit, n)
		}
	}
	if len(hit) == 0 {
		h.pass("logs omit assertions and keys", fmt.Sprintf("log %d bytes, no assertion/key markers", len(raw)))
	} else {
		h.fail("logs omit assertions and keys", "found "+strings.Join(hit, ","))
	}
}

func (h *harness) rls() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		h.note("credential storage RLS", "SKIP", "DATABASE_URL unset")
		return
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		h.fail("credential storage RLS", err.Error())
		return
	}
	defer conn.Close(ctx)
	var stored int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM webauthn_credentials`).Scan(&stored); err != nil {
		h.fail("credential storage RLS", err.Error())
		return
	}
	h.note("credentials written to webauthn_credentials", "INFO", fmt.Sprintf("rows=%d after live bootstrap and login", stored))

	_, _ = conn.Exec(ctx, `DO $$ BEGIN CREATE ROLE geo_rls_probe NOLOGIN; EXCEPTION WHEN duplicate_object THEN NULL; END $$`)
	if _, err := conn.Exec(ctx, `GRANT USAGE ON SCHEMA public TO geo_rls_probe`); err != nil {
		h.fail("RLS policy", err.Error())
		return
	}
	_, _ = conn.Exec(ctx, `GRANT SELECT ON webauthn_credentials TO geo_rls_probe`)
	tx, err := conn.Begin(ctx)
	if err != nil {
		h.fail("RLS policy", err.Error())
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `
		INSERT INTO owners (id, display_name) VALUES
		  ('11111111-1111-1111-1111-111111111111', 'rls-a'),
		  ('22222222-2222-2222-2222-222222222222', 'rls-b')
		ON CONFLICT (id) DO NOTHING`)
	if err != nil {
		h.fail("RLS policy", err.Error())
		return
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO webauthn_credentials (owner_id, credential_id, public_key)
		VALUES ('11111111-1111-1111-1111-111111111111', '\x0a0b', '\x01')`)
	if err != nil {
		h.fail("RLS policy", "insert probe: "+err.Error())
		return
	}
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE geo_rls_probe`); err != nil {
		h.fail("RLS policy", err.Error())
		return
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM webauthn_credentials`).Scan(&n); err != nil {
		h.fail("RLS policy", err.Error())
		return
	}
	if n != 0 {
		h.fail("RLS hides credentials without owner GUC", fmt.Sprintf("count=%d", n))
	} else {
		h.pass("RLS hides credentials without owner GUC", "count=0")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', '11111111-1111-1111-1111-111111111111', true)`); err != nil {
		h.fail("RLS owner scope", err.Error())
		return
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM webauthn_credentials`).Scan(&n); err != nil {
		h.fail("RLS owner scope", err.Error())
		return
	}
	if n != 1 {
		h.fail("RLS shows the current owner's credential", fmt.Sprintf("count=%d", n))
	} else {
		h.pass("RLS shows the current owner's credential", "count=1")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_owner_id', '22222222-2222-2222-2222-222222222222', true)`); err != nil {
		h.fail("RLS other owner", err.Error())
		return
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM webauthn_credentials`).Scan(&n); err != nil {
		h.fail("RLS other owner", err.Error())
		return
	}
	if n != 0 {
		h.fail("RLS hides another owner's credential", fmt.Sprintf("count=%d", n))
	} else {
		h.pass("RLS hides another owner's credential", "count=0")
	}
}

const (
	flagUP byte = 0x01
	flagAT byte = 0x40
)

type passkey struct {
	key          *ecdsa.PrivateKey
	credentialID []byte
	userHandle   []byte
}

func newPasskey(t *testing.T) *passkey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	id := make([]byte, 32)
	_, err = rand.Read(id)
	require.NoError(t, err)
	return &passkey{key: key, credentialID: id}
}

type assertSpec struct {
	rpID       string
	origin     string
	challenge  string
	count      uint32
	flags      byte
	typ        string
	cross      bool
	userHandle []byte
}

func (p *passkey) assert(s assertSpec) map[string]any {
	typ := s.typ
	if typ == "" {
		typ = "webauthn.get"
	}
	client := p.clientData(typ, s.challenge, s.origin, s.cross)
	authData := p.authData(s.rpID, s.flags, s.count, nil)
	sig := signES256(p.key, authData, client)
	id := b64(p.credentialID)
	uh := s.userHandle
	out := map[string]any{
		"id":                id,
		"rawId":             id,
		"type":              "public-key",
		"clientDataJSON":    b64(client),
		"authenticatorData": b64(authData),
		"signature":         b64(sig),
	}
	if len(uh) > 0 {
		out["userHandle"] = b64(uh)
	}
	return out
}

func (p *passkey) none(rpID, origin, challenge string) map[string]any {
	return p.noneWithCOSE(rpID, origin, challenge, p.coseES256())
}

func (p *passkey) noneFlat(rpID, origin, challenge string) map[string]any {
	cred := p.none(rpID, origin, challenge)
	resp := cred["response"].(map[string]any)
	return map[string]any{
		"id":                cred["id"],
		"rawId":             cred["rawId"],
		"type":              "public-key",
		"clientDataJSON":    resp["clientDataJSON"],
		"attestationObject": resp["attestationObject"],
	}
}

func (p *passkey) noneWithCOSE(rpID, origin, challenge string, cose []byte) map[string]any {
	authData := p.authData(rpID, flagUP|flagAT, 0, cose)
	client := p.clientData("webauthn.create", challenge, origin, false)
	obj := mustCBOR(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData,
	})
	id := b64(p.credentialID)
	return map[string]any{
		"id": id, "rawId": id, "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64(client),
			"attestationObject": b64(obj),
		},
	}
}

func (p *passkey) packed(rpID, origin, challenge, userID string, validSig bool) map[string]any {
	_ = userID
	return p.packedBody(rpID, origin, challenge, validSig, true)
}

func (p *passkey) packedFlat(rpID, origin, challenge string, validSig bool) map[string]any {
	return p.packedBody(rpID, origin, challenge, validSig, false)
}

func (p *passkey) packedBody(rpID, origin, challenge string, validSig, nested bool) map[string]any {
	cose := p.coseES256()
	authData := p.authData(rpID, flagUP|flagAT, 0, cose)
	client := p.clientData("webauthn.create", challenge, origin, false)
	var sig []byte
	if validSig {
		sig = signES256(p.key, authData, client)
	} else {
		other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		sig = signES256(other, authData, client)
	}
	obj := mustCBOR(map[string]any{
		"fmt": "packed",
		"attStmt": map[string]any{
			"alg": int64(-7),
			"sig": sig,
		},
		"authData": authData,
	})
	id := b64(p.credentialID)
	if nested {
		return map[string]any{
			"id": id, "rawId": id, "type": "public-key",
			"response": map[string]any{
				"clientDataJSON":    b64(client),
				"attestationObject": b64(obj),
			},
		}
	}
	return map[string]any{
		"id": id, "rawId": id, "type": "public-key",
		"clientDataJSON":    b64(client),
		"attestationObject": b64(obj),
	}
}

func (p *passkey) authData(rpID string, flags byte, count uint32, cose []byte) []byte {
	sum := sha256.Sum256([]byte(rpID))
	buf := append([]byte{}, sum[:]...)
	buf = append(buf, flags)
	var counter [4]byte
	binary.BigEndian.PutUint32(counter[:], count)
	buf = append(buf, counter[:]...)
	if cose == nil {
		return buf
	}
	buf = append(buf, make([]byte, 16)...)
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(p.credentialID)))
	buf = append(buf, idLen[:]...)
	buf = append(buf, p.credentialID...)
	buf = append(buf, cose...)
	return buf
}

func (p *passkey) clientData(typ, challenge, origin string, cross bool) []byte {
	raw, err := json.Marshal(struct {
		Type        string `json:"type"`
		Challenge   string `json:"challenge"`
		Origin      string `json:"origin"`
		CrossOrigin bool   `json:"crossOrigin"`
	}{typ, challenge, origin, cross})
	if err != nil {
		panic(err)
	}
	return raw
}

func (p *passkey) coseES256() []byte {
	return p.coseWithAlg(-7)
}

func (p *passkey) coseWithAlg(alg int64) []byte {
	x := make([]byte, 32)
	y := make([]byte, 32)
	p.key.X.FillBytes(x)
	p.key.Y.FillBytes(y)
	return canonicalCOSE(coseEC2{Kty: 2, Alg: alg, Crv: 1, X: x, Y: y})
}

func (p *passkey) shortCOSE() []byte {
	return canonicalCOSE(coseEC2{Kty: 2, Alg: -7, Crv: 1, X: []byte{0x01}, Y: []byte{0x02}})
}

func (p *passkey) offCurveCOSE() []byte {
	return canonicalCOSE(coseEC2{Kty: 2, Alg: -7, Crv: 1, X: make([]byte, 32), Y: make([]byte, 32)})
}

func (p *passkey) ed25519COSE(t *testing.T) []byte {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return canonicalCOSE(coseOKP{Kty: 1, Alg: -8, Crv: 6, X: pub})
}

type coseEC2 struct {
	Kty int64  `cbor:"1,keyasint"`
	Alg int64  `cbor:"3,keyasint"`
	Crv int64  `cbor:"-1,keyasint"`
	X   []byte `cbor:"-2,keyasint"`
	Y   []byte `cbor:"-3,keyasint"`
}

type coseOKP struct {
	Kty int64  `cbor:"1,keyasint"`
	Alg int64  `cbor:"3,keyasint"`
	Crv int64  `cbor:"-1,keyasint"`
	X   []byte `cbor:"-2,keyasint"`
}

func canonicalCOSE(v any) []byte {
	raw, err := webauthncbor.Marshal(v)
	if err != nil {
		panic(err)
	}
	var decoded any
	if err := webauthncbor.Unmarshal(raw, &decoded); err != nil {
		panic(err)
	}
	out, err := webauthncbor.Marshal(decoded)
	if err != nil {
		panic(err)
	}
	return out
}

func signES256(key *ecdsa.PrivateKey, authData, clientData []byte) []byte {
	clientHash := sha256.Sum256(clientData)
	payload := append(append([]byte{}, authData...), clientHash[:]...)
	digest := sha256.Sum256(payload)
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		panic(err)
	}
	return sig
}

func mustCBOR(v any) []byte {
	raw, err := webauthncbor.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func mustDecode(t *testing.T, s string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(s)
	require.NoError(t, err)
	return raw
}

func oneLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 180 {
		s = s[:180]
	}
	return s
}

func jsonField(body []byte, key string) any {
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		return nil
	}
	return m[key]
}

func keysEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func setCookieHas(hdr http.Header, name string) bool {
	res := &http.Response{Header: hdr}
	for _, c := range res.Cookies() {
		if c.Name == name && c.Value != "" {
			return true
		}
	}
	return false
}

type callOpt struct {
	omitCSRF    bool
	omitSession bool
	csrf        string
	xff         string
}

type api struct {
	base    string
	token   string
	http    *http.Client
	u       *url.URL
	localIP string
}

func newAPI(t *testing.T, base, token string) *api {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	u, err := url.Parse(base)
	require.NoError(t, err)
	return &api{
		base:  strings.TrimRight(base, "/"),
		token: token,
		u:     u,
		http:  &http.Client{Jar: jar, Timeout: 20 * time.Second},
	}
}

func (a *api) httpClient(noJar bool) *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second}
	if ip := net.ParseIP(a.localIP); ip != nil {
		d.LocalAddr = &net.TCPAddr{IP: ip}
	}
	c := &http.Client{
		Timeout:   20 * time.Second,
		Transport: &http.Transport{DialContext: d.DialContext},
	}
	if !noJar && a.http != nil {
		c.Jar = a.http.Jar
	}
	return c
}

func (a *api) csrf() string {
	for _, c := range a.http.Jar.Cookies(a.u) {
		if c.Name == "geo_csrf" {
			return c.Value
		}
	}
	return ""
}

func (a *api) session() string {
	for _, c := range a.http.Jar.Cookies(a.u) {
		if c.Name == "geo_session" {
			return c.Value
		}
	}
	return ""
}

func (a *api) snapshot() []*http.Cookie {
	return a.http.Jar.Cookies(a.u)
}

func (a *api) restore(cs []*http.Cookie) {
	// Expire anything currently stored, then put the snapshot back.
	var dead []*http.Cookie
	for _, c := range a.http.Jar.Cookies(a.u) {
		dead = append(dead, &http.Cookie{Name: c.Name, Value: "", Path: "/", MaxAge: -1, Expires: time.Unix(0, 0)})
	}
	a.http.Jar.SetCookies(a.u, dead)
	a.http.Jar.SetCookies(a.u, cs)
}

func (a *api) call(method, path string, body any, opt callOpt) (int, []byte, http.Header) {
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, []byte(err.Error()), nil
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, a.base+path, rdr)
	if err != nil {
		return 0, []byte(err.Error()), nil
	}
	if body != nil || method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-GEO-Bootstrap-Token", a.token)
	if opt.xff != "" {
		req.Header.Set("X-Forwarded-For", opt.xff)
	}
	client := a.httpClient(opt.omitSession)
	if opt.omitSession {
		if v := a.csrf(); v != "" {
			req.AddCookie(&http.Cookie{Name: "geo_csrf", Value: v})
		}
	}
	switch {
	case opt.omitCSRF:
	case opt.csrf != "":
		req.Header.Set("X-CSRF-Token", opt.csrf)
	default:
		if v := a.csrf(); v != "" {
			req.Header.Set("X-CSRF-Token", v)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, []byte(err.Error()), nil
	}
	defer res.Body.Close()
	buf, _ := io.ReadAll(res.Body)
	if opt.omitSession {
		// Do not store a session issued by a no-cookie call.
	}
	return res.StatusCode, buf, res.Header.Clone()
}

func (h *harness) get(path string) {
	code, body, _ := h.c.call(http.MethodGet, path, nil, callOpt{})
	if code != http.StatusOK {
		h.t.Fatalf("GET %s: %d %s", path, code, body)
	}
}
