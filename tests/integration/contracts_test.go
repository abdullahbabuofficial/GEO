package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

var pathParamPattern = regexp.MustCompile(`\{[^}]+\}`)

func normalizeContractPath(p string) string {
	p = strings.TrimSpace(p)
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return pathParamPattern.ReplaceAllString(p, "{param}")
}

func isDocumentedScope(path string) bool {
	return path == "/healthz" ||
		path == "/readyz" ||
		path == "/metrics" ||
		strings.HasPrefix(path, "/api/v1/")
}

func isTrackedHTTPMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

type openAPIDoc struct {
	OpenAPI string                    `yaml:"openapi"`
	Paths   map[string]map[string]any `yaml:"paths"`
}

func TestOpenAPICoversAllCoreAPIRoutes(t *testing.T) {
	store := auth.NewMemoryStore()
	authSvc := &auth.Service{
		Store:          store,
		BootstrapToken: "contract-test-bootstrap-token",
		RPID:           "localhost",
		RPOrigins:      []string{"https://localhost:8443"},
		SessionTTL:     auth.DefaultSessionTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
		CookieName:     "geo_session",
	}
	api := &handlers.API{
		Auth:  authSvc,
		Store: store,
	}

	router, ok := handlers.NewRouter(api, authSvc).(chi.Routes)
	require.True(t, ok, "handlers.NewRouter must return chi.Routes")

	specPath := filepath.Join("..", "..", "contracts", "openapi", "openapi.yaml")
	raw, err := os.ReadFile(specPath)
	require.NoError(t, err, "read openapi.yaml")

	var doc openAPIDoc
	require.NoError(t, yaml.Unmarshal(raw, &doc), "parse openapi.yaml")
	require.NotEmpty(t, doc.OpenAPI, "openapi version must be set")
	require.NotEmpty(t, doc.Paths, "openapi paths must not be empty")

	// Index OpenAPI (METHOD, normalizedPath) -> original OpenAPI path.
	documented := make(map[string]string)
	for rawPath, pathItem := range doc.Paths {
		norm := normalizeContractPath(rawPath)
		for key := range pathItem {
			method := strings.ToUpper(key)
			if !isTrackedHTTPMethod(method) {
				continue
			}
			documented[method+" "+norm] = rawPath
		}
	}

	var walked int
	var missing []string
	err = chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		method = strings.ToUpper(method)
		if !isTrackedHTTPMethod(method) {
			return nil
		}
		norm := normalizeContractPath(route)
		if !isDocumentedScope(norm) {
			return nil
		}
		walked++
		key := method + " " + norm
		if _, found := documented[key]; !found {
			missing = append(missing, fmt.Sprintf("%s %s (normalized: %s)", method, route, norm))
		}
		return nil
	})
	require.NoError(t, err, "chi.Walk router")
	require.Greater(t, walked, 0, "expected core-api router to register routes")

	sort.Strings(missing)
	require.Empty(t, missing, "registered core-api routes missing from contracts/openapi/openapi.yaml:\n  %s", strings.Join(missing, "\n  "))

	// Also verify AsyncAPI YAML parses cleanly.
	asyncPath := filepath.Join("..", "..", "contracts", "asyncapi", "asyncapi.yaml")
	asyncRaw, err := os.ReadFile(asyncPath)
	require.NoError(t, err, "read asyncapi.yaml")
	var asyncDoc map[string]any
	require.NoError(t, yaml.Unmarshal(asyncRaw, &asyncDoc), "parse asyncapi.yaml")
	require.NotEmpty(t, asyncDoc["asyncapi"], "asyncapi version must be set")
}

func TestSchemasAreValidJSON(t *testing.T) {
	pattern := filepath.Join("..", "..", "contracts", "schemas", "*.json")
	files, err := filepath.Glob(pattern)
	require.NoError(t, err, "glob schema files")
	require.NotEmpty(t, files, "expected JSON schema files in contracts/schemas/")

	sort.Strings(files)
	for _, f := range files {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			raw, err := os.ReadFile(f)
			require.NoError(t, err)

			var schema map[string]any
			require.NoError(t, json.Unmarshal(raw, &schema), "schema must be valid JSON")
			require.NotEmpty(t, schema["$schema"], "$schema must be present")
			require.NotEmpty(t, schema["title"], "title must be present")
			require.NotEmpty(t, schema["type"], "type must be present")
		})
	}
}
