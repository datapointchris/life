package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/datapointchris/goclilogin"

	"github.com/datapointchris/life/cli/internal/config"
)

const (
	serviceClientID = "life-svc-worker"
	serviceSecret   = "service-secret"
	serviceToken    = "service-access-token"
)

// serviceIDP grants a token only to serviceClientID presenting serviceSecret in
// a Basic header and naming exactly the scopes life asks for. Anything else gets
// the refusal Authelia sends.
func serviceIDP(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": srv.URL, "token_endpoint": srv.URL + "/token"})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id, secret, ok := r.BasicAuth()
		if !ok || id != serviceClientID || secret != serviceSecret {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		if r.FormValue("grant_type") != "client_credentials" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_scope"}`))
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"` + serviceToken + `","token_type":"bearer","expires_in":300}`))
	})
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("traceparent") != "" || r.Header.Get("baggage") != "" {
			t.Errorf("the provider's %s received the run's trace, which only life's API is sent", r.URL.Path)
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// asService points life at idp and api as serviceClientID holding secret, with a
// state directory the test can inspect afterwards.
func asService(t *testing.T, idp, api, secret string) string {
	t.Helper()
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	configure(t, api, idp, serviceClientID)
	t.Setenv(config.ClientSecretEnv, secret)
	return state
}

func runService(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := NewRootCommand()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestService_AReadCarriesTheClientCredentialsToken(t *testing.T) {
	var authorization string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(api.Close)
	state := asService(t, serviceIDP(t).URL, api.URL, serviceSecret)

	if _, err := runService(t, "tasks", "list"); err != nil {
		t.Fatalf("list as a service: %v", err)
	}
	if authorization != "Bearer "+serviceToken {
		t.Errorf("the API saw Authorization %q, want the service token", authorization)
	}
	entries, _ := os.ReadDir(state)
	if len(entries) != 0 {
		t.Errorf("a service run wrote %v under its state directory, want nothing stored", entries)
	}
}

// A run started under a trace sends it to life's API, so the API's span sits
// under whatever ran the command. runLine goes through goclikit.Execute, which
// is what reads the environment.
func TestService_ARunSendsTheTraceItWasStartedUnderToTheAPI(t *testing.T) {
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	const inherited = "session.id=s-1,flow.id=f-2;origin=agent"
	t.Setenv("TRACEPARENT", "00-"+traceID+"-00f067aa0ba902b7-01")
	t.Setenv("BAGGAGE", inherited)
	var received http.Header
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(api.Close)
	asService(t, serviceIDP(t).URL, api.URL, serviceSecret)

	if err := runLine(t, "tasks", "list"); err != nil {
		t.Fatalf("list under a trace: %v", err)
	}
	if got := received.Get("traceparent"); !strings.HasPrefix(got, "00-"+traceID+"-") {
		t.Errorf("the API saw traceparent %q, want trace id %s", got, traceID)
	}
	// Baggage serializes its members in no fixed order.
	members := func(header string) []string { return slices.Sorted(slices.Values(strings.Split(header, ","))) }
	if got := received.Get("baggage"); !slices.Equal(members(got), members(inherited)) {
		t.Errorf("the API saw baggage %q, want %q whole", got, inherited)
	}
}

func TestService_ARefusedSecretNamesTheSecretRatherThanALogin(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the API was called without a token")
	}))
	t.Cleanup(api.Close)
	asService(t, serviceIDP(t).URL, api.URL, "wrong-secret")

	_, err := runService(t, "tasks", "list")
	if err == nil || !strings.Contains(err.Error(), "LIFE_CLIENT_SECRET") || strings.Contains(err.Error(), "auth login") {
		t.Errorf("got %v, want the secret named and no login suggested", err)
	}
}

func TestService_StatusAsksTheProvider(t *testing.T) {
	idp := serviceIDP(t)

	asService(t, idp.URL, "http://127.0.0.1:9", serviceSecret)
	out, err := runService(t, "auth", "status", "--json")
	var report struct {
		LoggedIn bool   `json:"logged_in"`
		Type     string `json:"type"`
		Session  string `json:"session"`
	}
	if err != nil || json.Unmarshal([]byte(out), &report) != nil || !report.LoggedIn || report.Type != "service_account" || report.Session != "live" {
		t.Errorf("status with a good secret: err %v, output %s, want logged in, service_account and live", err, out)
	}

	asService(t, idp.URL, "http://127.0.0.1:9", "wrong-secret")
	out, err = runService(t, "auth", "status")
	if exitCodeFor(err) != 1 || !strings.Contains(out, "LIFE_CLIENT_SECRET") || strings.Contains(out, "auth login") {
		t.Errorf("status with a refused secret: exit %d, output %q, want 1 and the secret named", exitCodeFor(err), out)
	}
}

// A service stores no token, so with the provider down its next command fails
// too. A job gating on status has to see that.
func TestService_StatusWithTheProviderDownExitsOne(t *testing.T) {
	asService(t, "http://127.0.0.1:9", "http://127.0.0.1:9", serviceSecret)
	out, err := runService(t, "auth", "status", "--json")
	var report struct {
		LoggedIn bool   `json:"logged_in"`
		Session  string `json:"session"`
	}
	if exitCodeFor(err) != 1 || json.Unmarshal([]byte(out), &report) != nil || report.LoggedIn || report.Session != "unverified" {
		t.Errorf("status with the provider down: exit %d, output %s, want 1, not logged in, unverified", exitCodeFor(err), out)
	}
}

func TestService_LoginAndLogoutAreRefused(t *testing.T) {
	asService(t, serviceIDP(t).URL, "http://127.0.0.1:9", serviceSecret)
	for _, verb := range []string{"login", "logout"} {
		_, err := runService(t, "auth", verb)
		if err == nil || !strings.Contains(err.Error(), "LIFE_CLIENT_SECRET") {
			t.Errorf("auth %s: got %v, want it refused with the secret named", verb, err)
		}
	}
}

func TestService_ARouteOutsideTheScopeReportsTheAPIsMessage(t *testing.T) {
	message := "Access denied: Route is outside this client's scopes; they reach only GET /api/v1/tasks"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Forbidden", "message": message})
	}))
	t.Cleanup(api.Close)
	asService(t, serviceIDP(t).URL, api.URL, serviceSecret)

	_, err := runService(t, "tasks", "list")
	if err == nil || !strings.Contains(err.Error(), serviceClientID) || !strings.Contains(err.Error(), message) || strings.Contains(err.Error(), "auth login") {
		t.Errorf("got %v, want the client and the API's message whole, and no login suggested", err)
	}
}

// serviceIDP grants whatever scopes the CLI asks for. So a scope the API
// renamed, or a route `life overview` sends that the API stopped listing, passes
// every other test here and answers 403 to every service run.
func TestService_OverviewSendsOnlyRoutesTheRequestedScopeReaches(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/life/api/testdata/client-scopes.json")
	if err != nil {
		t.Fatalf("read the API's scope table — run tests/life/api/test_client_scopes.py to write it: %v", err)
	}
	var reaches map[string][]string
	if err := json.Unmarshal(raw, &reaches); err != nil {
		t.Fatalf("decode the API's scope table: %v", err)
	}

	// A {name} in these templates is a UUID or a number. Matched as any segment,
	// /articles/{id} would also take /articles/current, which FastAPI routes to
	// another handler. A {name:path} is FastAPI's path converter, which takes any
	// segments.
	reference := `(?:[0-9]+|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`
	wildcard := regexp.MustCompile(`\{[^}]*\}`)
	scopes := config.Service(goclilogin.Deployment{}).Scopes
	var listed []*regexp.Regexp
	for _, scope := range scopes {
		for _, template := range reaches[scope] {
			var pattern strings.Builder
			last := 0
			for _, at := range wildcard.FindAllStringIndex(template, -1) {
				pattern.WriteString(regexp.QuoteMeta(template[last:at[0]]))
				if strings.HasSuffix(template[at[0]:at[1]], ":path}") {
					pattern.WriteString(".+")
				} else {
					pattern.WriteString(reference)
				}
				last = at[1]
			}
			pattern.WriteString(regexp.QuoteMeta(template[last:]))
			listed = append(listed, regexp.MustCompile("^"+pattern.String()+"$"))
		}
	}

	// The overview sends its reads at once, so the handler runs concurrently.
	var mu sync.Mutex
	var sent []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sent = append(sent, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`null`))
	}))
	t.Cleanup(api.Close)
	asService(t, serviceIDP(t).URL, api.URL, serviceSecret)
	if _, err := runService(t, "overview", "--json"); err != nil {
		t.Fatalf("run as a service: %v", err)
	}
	if len(sent) == 0 {
		t.Fatal("sent nothing to hold against the scopes")
	}
	for _, request := range sent {
		if !slices.ContainsFunc(listed, func(re *regexp.Regexp) bool { return re.MatchString(request) }) {
			t.Errorf("sent %s, which the API lists for none of %v", request, scopes)
		}
	}
}

func TestHandedToken_AReadCarriesTheTokenTheCommandHands(t *testing.T) {
	var authorization string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(api.Close)
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	command := filepath.Join(root, "hand-token")
	script := "#!/bin/sh\necho '{\"access_token\": \"handed-access-token\", \"expires_in\": 300}'\n"
	if err := os.WriteFile(command, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "life"), 0o700); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("api = %q\nclient_id = %q\ntoken_command = [%q]\n", api.URL, serviceClientID, command)
	if err := os.WriteFile(filepath.Join(root, "life", "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := runService(t, "tasks", "list"); err != nil {
		t.Fatalf("list on a handed token: %v", err)
	}
	if authorization != "Bearer handed-access-token" {
		t.Errorf("the API saw Authorization %q, want the handed token", authorization)
	}
	t.Setenv(config.ClientSecretEnv, serviceSecret)
	if _, err := runService(t, "tasks", "list"); err == nil || !strings.Contains(err.Error(), "two credentials") {
		t.Errorf("a token_command beside %s: err = %v", config.ClientSecretEnv, err)
	}
}
