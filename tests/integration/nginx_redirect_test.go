package integration

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNginxAdminRedirectKeepsQueryAndHostIsNormalized(t *testing.T) {
	root := filepath.Join("..", "..", "infrastructure")
	var confs []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if strings.HasSuffix(name, ".conf") || strings.Contains(path, "nginx") && (strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".tpl")) {
			confs = append(confs, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(confs) == 0 {
		t.Fatal("expected nginx config under infrastructure/")
	}
	var sawAdmin bool
	for _, path := range confs {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(body)
		if strings.Contains(text, "$http_host") && !strings.Contains(text, "Do not forward the raw $http_host") {
			t.Fatalf("%s still forwards $http_host", path)
		}
		if strings.Contains(text, "return 301 /admin/;") {
			t.Fatalf("%s drops the query string on /admin", path)
		}
		if strings.Contains(text, "return 301 /admin/$is_args$args;") {
			sawAdmin = true
		}
	}
	if !sawAdmin {
		t.Fatal("no nginx conf redirects /admin with $is_args$args")
	}

	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker not available for the live redirect check")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	dir := t.TempDir()
	conf := fmt.Sprintf(`events {}
http {
  absolute_redirect off;
  server {
    listen 80;
    location = /admin { return 301 /admin/$is_args$args; }
    location = /app { return 301 /app/$is_args$args; }
  }
}
`)
	if err := os.WriteFile(filepath.Join(dir, "nginx.conf"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("geo-nginx-redirect-%d", port)
	run := exec.Command("docker", "run", "--rm", "-d", "--name", name,
		"-p", fmt.Sprintf("127.0.0.1:%d:80", port),
		"-v", filepath.Join(dir, "nginx.conf")+":/etc/nginx/nginx.conf:ro",
		"nginx:1.27-alpine")
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("docker run nginx: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", name).Run()
	})

	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	var resp *http.Response
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err = client.Get(fmt.Sprintf("http://127.0.0.1:%d/admin?x=1", port))
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("nginx did not accept /admin?x=1: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Location"); got != "/admin/?x=1" {
		t.Fatalf("Location %q, want /admin/?x=1", got)
	}
}
