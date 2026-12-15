// soakattest bootstraps the owner with a software passkey so soak.sh can
// obtain a session cookie. Empty attestations are rejected.
//
//	go run ./scripts/soakattest -base http://127.0.0.1:8080 -cookie-jar /tmp/cookies
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
)

func main() {
	base := flag.String("base", "http://127.0.0.1:8080", "core-api base URL")
	token := flag.String("token", os.Getenv("GEO_OWNER_BOOTSTRAP_TOKEN"), "bootstrap token")
	origin := flag.String("origin", "http://127.0.0.1:8080", "WebAuthn clientData origin")
	rpid := flag.String("rpid", "localhost", "WebAuthn rpId")
	name := flag.String("name", "Soak Owner", "owner display name")
	jarPath := flag.String("cookie-jar", "", "Netscape cookie jar to write")
	flag.Parse()

	if *token == "" {
		fmt.Fprintln(os.Stderr, "bootstrap token required")
		os.Exit(1)
	}
	*base = strings.TrimRight(*base, "/")

	optsBody, hdr, err := postJSON(*base+"/api/v1/auth/setup/options", map[string]any{
		"display_name": *name,
	}, *token, nil)
	if err != nil {
		fail(err)
	}
	var opts auth.PublicKeyCredentialCreationOptions
	if err := json.Unmarshal(optsBody, &opts); err != nil {
		fail(err)
	}
	soft, err := auth.NewSoftwareAuthenticator()
	if err != nil {
		fail(err)
	}
	att, err := soft.Create(auth.SoftwareCeremony{
		RPID:      *rpid,
		Origin:    *origin,
		Challenge: opts.Challenge,
	})
	if err != nil {
		fail(err)
	}
	_, hdr, err = postJSON(*base+"/api/v1/auth/setup", auth.SetupRequest{
		BootstrapToken: *token,
		DisplayName:    *name,
		CeremonyID:     opts.CeremonyID,
		Attestation:    att,
	}, *token, nil)
	if err != nil {
		fail(err)
	}
	cookie := sessionCookie(hdr, "geo_session")
	if cookie == nil {
		fail(fmt.Errorf("setup response did not set geo_session"))
	}
	if *jarPath != "" {
		if err := writeNetscapeJar(*jarPath, *base, cookie); err != nil {
			fail(err)
		}
	}
	fmt.Println("bootstrapped owner")
}

func postJSON(url string, body any, token string, _ http.Header) ([]byte, http.Header, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GEO-Bootstrap-Token", token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	buf, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, res.Header, fmt.Errorf("%s %s: %s", url, res.Status, strings.TrimSpace(string(buf)))
	}
	return buf, res.Header, nil
}

func sessionCookie(hdr http.Header, name string) *http.Cookie {
	res := &http.Response{Header: hdr}
	for _, c := range res.Cookies() {
		if c.Name == name && c.Value != "" {
			return c
		}
	}
	return nil
}

func writeNetscapeJar(path, base string, c *http.Cookie) error {
	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	host := u.Hostname()
	if host == "" {
		host = "127.0.0.1"
	}
	exp := c.Expires
	if exp.IsZero() {
		exp = time.Now().Add(time.Hour)
	}
	content := fmt.Sprintf("# Netscape HTTP Cookie File\n#HttpOnly_%s\tFALSE\t/\tFALSE\t%d\t%s\t%s\n",
		host, exp.Unix(), c.Name, c.Value)
	return os.WriteFile(path, []byte(content), 0o600)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "soakattest: %v\n", err)
	os.Exit(1)
}
