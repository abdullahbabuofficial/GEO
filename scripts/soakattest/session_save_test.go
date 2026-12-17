package main

import (
	"os"
	"strings"
	"testing"
)

func TestSessionPersistsAuthBeforeConsent(t *testing.T) {
	body, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	cookie := strings.Index(text, `if st.SessionCookie == ""`)
	save := strings.Index(text, "Persist the passkey and sign count")
	consent := strings.Index(text, `"/api/v1/consents"`)
	enroll := strings.Index(text, `"/api/v1/devices/enroll/start"`)
	if cookie < 0 || save < 0 || consent < 0 || enroll < 0 {
		t.Fatal("session flow markers missing")
	}
	if !(cookie < save && save < consent && consent < enroll) {
		t.Fatalf("auth state must be saved after the session cookie check and before consent and enroll (cookie=%d save=%d consent=%d enroll=%d)", cookie, save, consent, enroll)
	}
}
