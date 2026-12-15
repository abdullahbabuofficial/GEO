package contract

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"
)

func TestCoreRoutesAgainstOpenAPI(t *testing.T) {
	root := repoRoot(t)
	specSet := openAPIPaths(t, filepath.Join(root, "contracts", "openapi", "openapi.yaml"))

	store := auth.NewMemoryStore()
	svc := &auth.Service{
		Store: store, BootstrapToken: "x", RPID: "localhost",
		RPOrigins:   []string{"http://localhost"},
		CookieName:  "geo_session",
		SessionTTL:  auth.DefaultSessionTTL(),
		StepUpTTL:   auth.DefaultStepUpTTL(),
		CeremonyTTL: auth.DefaultCeremonyTTL(),
	}
	api := &handlers.API{Auth: svc, Store: store}
	r, ok := handlers.NewRouter(api, svc).(chi.Routes)
	if !ok {
		t.Fatal("router is not chi.Routes")
	}
	implSet := map[string]bool{}
	if err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		implSet[method+" "+normalizeRoute(route)] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var undocumented, missing []string
	for p := range implSet {
		if !specSet[p] && !knownUndocumented[p] {
			undocumented = append(undocumented, p)
		}
	}
	for p := range specSet {
		if !implSet[p] && !knownSpecOnly[p] && !knownUnimplemented[p] {
			missing = append(missing, p)
		}
	}
	sort.Strings(undocumented)
	sort.Strings(missing)
	if len(undocumented) > 0 || len(missing) > 0 {
		var impl []string
		for p := range implSet {
			impl = append(impl, p)
		}
		sort.Strings(impl)
		t.Fatalf("openapi drift\nundocumented:\n%s\nmissing from core-api:\n%s\nimplemented:\n%s",
			strings.Join(undocumented, "\n"), strings.Join(missing, "\n"), strings.Join(impl, "\n"))
	}
}

// knownUndocumented routes are served by core-api but not listed in OpenAPI.
// They are spec drift, locked here so a new route fails this test.
var knownUndocumented = map[string]bool{
	"GET /healthz":                               true,
	"GET /readyz":                                true,
	"GET /metrics":                               true,
	"GET /api/v1/auth/register/options":          true,
	"POST /api/v1/auth/register/options":         true,
	"POST /api/v1/auth/register/verify":          true,
	"POST /api/v1/auth/webauthn/register/begin":  true,
	"POST /api/v1/auth/webauthn/register/finish": true,
	"POST /api/v1/auth/webauthn/login/begin":     true,
	"POST /api/v1/auth/webauthn/login/finish":    true,
	"PATCH /api/v1/auth/me":                      true,
	"GET /api/v1/auth/credentials":               true,
	"GET /api/v1/sessions":                       true,
	"DELETE /api/v1/sessions/{id}":               true,
	"POST /api/v1/sessions/rotate":               true,
	"GET /api/v1/locations/devices/{id}":         true,
	"GET /api/v1/trust":                          true,
	"DELETE /api/v1/devices/{id}":                true,
}

// knownSpecOnly paths are implemented by camara-bridge, not core-api.
var knownSpecOnly = map[string]bool{
	"POST /webhooks/camara": true,
}

// knownUnimplemented methods are in the OpenAPI document but core-api only
// serves the GET sibling. Locked so a new gap fails this test.
var knownUnimplemented = map[string]bool{
	"POST /api/v1/admin/backups":       true,
	"POST /api/v1/admin/subscriptions": true,
	"PUT /api/v1/admin/config":         true,
}

func normalizeRoute(route string) string {
	route = strings.TrimSuffix(route, "/")
	if route == "" {
		route = "/"
	}
	var b strings.Builder
	for i := 0; i < len(route); i++ {
		if route[i] == '{' {
			b.WriteString("{id}")
			for i < len(route) && route[i] != '}' {
				i++
			}
			continue
		}
		b.WriteByte(route[i])
	}
	return b.String()
}

func openAPIPaths(t *testing.T, path string) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for p, methods := range doc.Paths {
		for method := range methods {
			switch strings.ToLower(method) {
			case "get", "post", "put", "patch", "delete":
				out[strings.ToUpper(method)+" "+normalizeRoute(p)] = true
			}
		}
	}
	return out
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
