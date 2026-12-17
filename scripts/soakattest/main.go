// Command soakattest performs the WebAuthn bootstrap, login, device enroll,
// live ingest, and geofence steps used by scripts/soak.sh.
//
// State (passkey, session cookie, device secret) is stored in SOAK_STATE_FILE
// (default .soak/state.json, mode 0600) so a second run logs in instead of
// bootstrapping again.
package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/gorilla/websocket"
)

func main() {
	if len(os.Args) < 2 {
		fatalf("usage: soakattest session|ingest|geofence")
	}
	switch os.Args[1] {
	case "session":
		session()
	case "ingest":
		ingest()
	case "geofence":
		geofence()
	default:
		fatalf("unknown command %s", os.Args[1])
	}
}

func coreURL() string {
	if u := strings.TrimRight(os.Getenv("CORE_URL"), "/"); u != "" {
		return u
	}
	return "http://127.0.0.1:8080"
}

func ingestURL() string {
	if u := strings.TrimRight(os.Getenv("INGEST_URL"), "/"); u != "" {
		return u
	}
	return "http://127.0.0.1:8081"
}

func statePath() string {
	if p := os.Getenv("SOAK_STATE_FILE"); p != "" {
		return p
	}
	return ".soak/state.json"
}

type state struct {
	OwnerID       string `json:"owner_id"`
	CredentialID  string `json:"credential_id"`
	PrivateKey    string `json:"private_key"`
	AAGUID        string `json:"aaguid"`
	SignCount     uint32 `json:"sign_count"`
	SessionCookie string `json:"session_cookie"`
	CSRF          string `json:"csrf"`
	DeviceID      string `json:"device_id"`
	IngestSecret  string `json:"ingest_secret"`
	GeofenceID    string `json:"geofence_id"`
}

func session() {
	token := strings.TrimSpace(os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN"))
	if token == "" {
		fatalf("GEO_OWNER_BOOTSTRAP_TOKEN is empty")
	}
	client := newClient()
	me := getJSON(client, coreURL()+"/api/v1/auth/me")
	st := loadOptional()
	var authn *auth.SoftwareAuthenticator
	if me["setup_required"] == true {
		var err error
		authn, err = auth.NewSoftwareAuthenticator("localhost", "http://localhost:8080")
		if err != nil {
			fatalf("authenticator: %v", err)
		}
		opts := sendJSON(client, http.MethodPost, coreURL()+"/api/v1/auth/setup/options", map[string]any{
			"bootstrap_token": token,
			"display_name":    "Soak Owner",
		}, http.StatusOK)
		att, err := authn.CreateAttestation(str(opts, "challenge"))
		if err != nil {
			fatalf("attestation: %v", err)
		}
		res := sendJSON(client, http.MethodPost, coreURL()+"/api/v1/auth/setup", map[string]any{
			"bootstrap_token": token,
			"ceremony_id":     str(opts, "ceremonyId"),
			"display_name":    "Soak Owner",
			"attestation":     json.RawMessage(att),
			"friendly_name":   "Soak Passkey",
		}, http.StatusCreated)
		st = capture(authn, str(res, "ownerId"), client)
		fmt.Println("bootstrapped", st.OwnerID)
	} else {
		if st.PrivateKey == "" {
			fatalf("setup already completed and %s has no passkey; delete the database volume or restore that file", statePath())
		}
		authn = restore(st)
		_ = getJSON(client, coreURL()+"/api/v1/auth/me")
		opts := sendJSON(client, http.MethodPost, coreURL()+"/api/v1/auth/login/options", map[string]any{}, http.StatusOK)
		assertion, err := authn.CreateAssertion(str(opts, "challenge"), []byte(st.OwnerID))
		if err != nil {
			fatalf("assertion: %v", err)
		}
		res := sendJSON(client, http.MethodPost, coreURL()+"/api/v1/auth/login/verify", map[string]any{
			"ceremonyId": str(opts, "ceremonyId"),
			"assertion":  json.RawMessage(assertion),
		}, http.StatusOK)
		st.SignCount = authn.SignCount
		captured := capture(authn, st.OwnerID, client)
		captured.DeviceID = st.DeviceID
		captured.IngestSecret = st.IngestSecret
		captured.GeofenceID = st.GeofenceID
		st = captured
		fmt.Println("login", str(res, "sessionId"))
	}
	if st.SessionCookie == "" {
		fatalf("session cookie was not set")
	}
	// Persist the passkey and sign count before consent or enrollment. A later
	// failure must still leave a retry able to log in; bootstrap cannot be repeated.
	save(st)

	sendJSON(client, http.MethodPut, coreURL()+"/api/v1/consents", map[string]any{
		"purpose": "live_tracking",
		"granted": true,
		"version": "1",
	}, http.StatusOK)

	if st.DeviceID == "" || st.IngestSecret == "" {
		en := sendJSON(client, http.MethodPost, coreURL()+"/api/v1/devices/enroll/start", map[string]any{
			"label":    "Soak Phone",
			"platform": "android",
		}, http.StatusCreated)
		confirmClient := &http.Client{Timeout: 20 * time.Second}
		conf := sendJSON(confirmClient, http.MethodPost, coreURL()+"/api/v1/devices/enroll/confirm", map[string]any{
			"enrollment_token":  str(en, "enrollment_token"),
			"device_public_key": base64.RawURLEncoding.EncodeToString([]byte("soak-device-public-key")),
		}, http.StatusOK)
		st.DeviceID = str(en, "device_id")
		st.IngestSecret = str(conf, "ingest_secret")
		if st.DeviceID == "" || st.IngestSecret == "" {
			fatalf("enroll did not return device_id and ingest_secret")
		}
		fmt.Println("enrolled", st.DeviceID)
	} else {
		fmt.Println("reused_device", st.DeviceID)
	}
	save(st)
	fmt.Println("SESSION_OK")
}

func geofence() {
	st := load()
	client := authedClient(st)
	list := getJSON(client, coreURL()+"/api/v1/geofences")
	if fences, ok := list["geofences"].([]any); ok {
		for _, item := range fences {
			obj, _ := item.(map[string]any)
			if str(obj, "name") == "Soak Fence" && str(obj, "id") != "" {
				st.GeofenceID = str(obj, "id")
				save(st)
				fmt.Println("geofence_exists", st.GeofenceID)
				fmt.Println("GEOFENCE_OK")
				return
			}
		}
	}
	created := sendJSON(client, http.MethodPost, coreURL()+"/api/v1/geofences", map[string]any{
		"name": "Soak Fence",
		"center": map[string]any{
			"latitude":  37.7749,
			"longitude": -122.4194,
		},
		"radius_m": 250,
		"triggers": []string{"enter"},
	}, http.StatusCreated)
	st.GeofenceID = str(created, "id")
	if st.GeofenceID == "" {
		fatalf("geofence create returned no id")
	}
	save(st)
	got := getJSON(client, coreURL()+"/api/v1/geofences/"+st.GeofenceID)
	if str(got, "id") != st.GeofenceID {
		fatalf("geofence read id mismatch")
	}
	fmt.Println("geofence_created", st.GeofenceID)
	fmt.Println("GEOFENCE_OK")
}

func ingest() {
	st := load()
	if st.DeviceID == "" || st.IngestSecret == "" {
		fatalf("no enrolled device in %s; run soakattest session first", statePath())
	}
	seq := time.Now().UnixNano()
	ack := sendPoint(st, seq)
	fmt.Println(string(ack))
}

func sendPoint(st state, seq int64) []byte {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sessionID := "soak-session"
	sig := hmacHex([]byte(st.IngestSecret), fmt.Sprintf("%s|%s|%s|%s", st.DeviceID, sessionID, ts, ""))
	header := http.Header{}
	header.Set("X-Device-Id", st.DeviceID)
	header.Set("X-Device-Session", sessionID)
	header.Set("X-Device-Timestamp", ts)
	header.Set("X-Device-Signature", sig)
	conn, resp, err := (&websocket.Dialer{HandshakeTimeout: 5 * time.Second}).Dial(wsURL(ingestURL(), "/ws/v1/telemetry"), header)
	if err != nil {
		code := 0
		body := ""
		if resp != nil {
			code = resp.StatusCode
			b, _ := io.ReadAll(resp.Body)
			body = strings.TrimSpace(string(b))
			resp.Body.Close()
		}
		out, _ := json.Marshal(map[string]any{
			"ok": false, "http_status": code, "error": err.Error(), "body": body,
		})
		return out
	}
	defer conn.Close()
	lat, lon := 37.774900, -122.419400
	frameSig := hmacHex([]byte(st.IngestSecret), fmt.Sprintf("%s|%d|%.6f|%.6f|%s", st.DeviceID, seq, lat, lon, ts))
	msg := map[string]any{
		"type": "telemetry.point", "device_id": st.DeviceID, "seq": seq,
		"latitude": lat, "longitude": lon, "timestamp": ts, "signature": frameSig, "mocked": true,
	}
	if err := conn.WriteJSON(msg); err != nil {
		fatalf("write frame: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		fatalf("read ack: %v", err)
	}
	return data
}

func wsURL(base, path string) string {
	switch {
	case strings.HasPrefix(base, "https://"):
		base = "wss://" + strings.TrimPrefix(base, "https://")
	case strings.HasPrefix(base, "http://"):
		base = "ws://" + strings.TrimPrefix(base, "http://")
	}
	return strings.TrimRight(base, "/") + path
}

func hmacHex(key []byte, material string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(material))
	return hex.EncodeToString(mac.Sum(nil))
}

func newClient() *http.Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		fatalf("cookie jar: %v", err)
	}
	return &http.Client{Jar: jar, Timeout: 20 * time.Second}
}

func authedClient(st state) *http.Client {
	client := newClient()
	u, err := url.Parse(coreURL())
	if err != nil {
		fatalf("core url: %v", err)
	}
	cookies := []*http.Cookie{{Name: "geo_session", Value: st.SessionCookie, Path: "/"}}
	if st.CSRF != "" {
		cookies = append(cookies, &http.Cookie{Name: "geo_csrf", Value: st.CSRF, Path: "/"})
	}
	client.Jar.SetCookies(u, cookies)
	req, _ := http.NewRequest(http.MethodGet, coreURL()+"/api/v1/auth/me", nil)
	resp, err := client.Do(req)
	if err != nil {
		fatalf("session probe: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		fatalf("session probe HTTP %d", resp.StatusCode)
	}
	return client
}

func capture(a *auth.SoftwareAuthenticator, ownerID string, client *http.Client) state {
	pk, err := x509.MarshalECPrivateKey(a.PrivateKey)
	if err != nil {
		fatalf("marshal key: %v", err)
	}
	st := state{
		OwnerID:      ownerID,
		CredentialID: base64.RawURLEncoding.EncodeToString(a.CredentialID),
		PrivateKey:   base64.RawURLEncoding.EncodeToString(pk),
		AAGUID:       base64.RawURLEncoding.EncodeToString(a.AAGUID),
		SignCount:    a.SignCount,
	}
	req, _ := http.NewRequest(http.MethodGet, coreURL()+"/", nil)
	for _, c := range client.Jar.Cookies(req.URL) {
		switch c.Name {
		case "geo_session":
			st.SessionCookie = c.Value
		case "geo_csrf":
			st.CSRF = c.Value
		}
	}
	return st
}

func restore(st state) *auth.SoftwareAuthenticator {
	pkBytes, err := base64.RawURLEncoding.DecodeString(st.PrivateKey)
	if err != nil {
		fatalf("decode key: %v", err)
	}
	pk, err := x509.ParseECPrivateKey(pkBytes)
	if err != nil {
		fatalf("parse key: %v", err)
	}
	cred, err := base64.RawURLEncoding.DecodeString(st.CredentialID)
	if err != nil {
		fatalf("decode credential: %v", err)
	}
	aaguid, err := base64.RawURLEncoding.DecodeString(st.AAGUID)
	if err != nil {
		fatalf("decode aaguid: %v", err)
	}
	return &auth.SoftwareAuthenticator{
		RPID: "localhost", Origin: "http://localhost:8080",
		CredentialID: cred, PrivateKey: pk, SignCount: st.SignCount, AAGUID: aaguid,
		UserPresent: true, UserVerified: true,
	}
}

func save(st state) {
	path := statePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fatalf("mkdir state: %v", err)
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		fatalf("encode state: %v", err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		fatalf("write state: %v", err)
	}
}

func load() state {
	st := loadOptional()
	if st.SessionCookie == "" {
		fatalf("missing session in %s; run soakattest session first", statePath())
	}
	return st
}

func loadOptional() state {
	b, err := os.ReadFile(statePath())
	if err != nil {
		if os.IsNotExist(err) {
			return state{}
		}
		fatalf("read state: %v", err)
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		fatalf("decode state: %v", err)
	}
	return st
}

func getJSON(client *http.Client, url string) map[string]any {
	resp, err := client.Get(url)
	if err != nil {
		fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	out := decode(resp)
	if resp.StatusCode != http.StatusOK {
		fatalf("GET %s -> %d %v", url, resp.StatusCode, out)
	}
	return out
}

func sendJSON(client *http.Client, method, url string, body any, want int) map[string]any {
	raw, err := json.Marshal(body)
	if err != nil {
		fatalf("encode: %v", err)
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(raw))
	if err != nil {
		fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if client.Jar != nil {
		for _, c := range client.Jar.Cookies(req.URL) {
			if c.Name == "geo_csrf" {
				req.Header.Set("X-CSRF-Token", c.Value)
			}
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	out := decode(resp)
	if resp.StatusCode != want {
		fatalf("%s %s -> %d %v", method, url, resp.StatusCode, out)
	}
	return out
}

func decode(resp *http.Response) map[string]any {
	b, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return map[string]any{"raw": string(b), "status": resp.StatusCode}
	}
	return out
}

func str(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

// exitFunc is os.Exit in production. Tests replace it so a failed step can be
// observed without ending the test process.
var exitFunc = os.Exit

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "soakattest: "+format+"\n", args...)
	exitFunc(1)
}

// Ensure the ecdsa type stays referenced for key round-trip readers.
var _ *ecdsa.PrivateKey
