package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkspaceHandleGlobalOptionResolvesBeforeRequest(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		if r.URL.Path == "/v1/workspaces" {
			_, _ = io.WriteString(w, `{"workspaces":[{"id":"workspace-1","handle":"acme"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"playbooks":[]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"--workspace", "acme", "playbook", "search", "onboarding"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	if len(paths) != 2 || paths[1] != "/v1/playbooks?query=onboarding&workspaceId=workspace-1" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestExplicitPersonalWorkspace(t *testing.T) {
	for _, test := range []struct {
		name, workspace, token, requestURI, body string
		args                                     []string
	}{
		{
			name: "flag overrides saved workspace", args: []string{"--workspace", "null", "review", "list"},
			requestURI: "/v1/reviews?workspaceId=",
		},
		{
			name: "flag overrides environment and request query", workspace: "acme",
			args:       []string{"review", "list", "--request", `{"workspaceId":"other","pageSize":5}`, "-w", "null"},
			requestURI: "/v1/reviews?pageSize=5&workspaceId=",
		},
		{
			name: "environment override with an API token", workspace: "null", token: "test-token",
			args: []string{"review", "get", "--personal"}, requestURI: "/v1/reviews/latest?personal=true&workspaceId=",
		},
		{
			name: "token creation sends a JSON null", args: []string{"--workspace=null", "token", "create"},
			requestURI: "/v1/cli/tokens", body: `{"workspaceId":null}`,
		},
		{
			name: "omission preserves API token default", token: "test-token",
			args: []string{"review", "list"}, requestURI: "/v1/reviews",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var gotURI, gotBody string
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				gotURI = r.URL.RequestURI()
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				gotBody = string(body)
				_, _ = io.WriteString(w, `{}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			t.Setenv("EPISMO_WORKSPACE", test.workspace)
			t.Setenv("EPISMO_TOKEN", test.token)
			if err := writeConfig(cliConfig{DefaultWorkspace: &savedWorkspace{ID: "workspace-1", Handle: "acme"}}); err != nil {
				t.Fatal(err)
			}
			if err := writeCredentials(storedCredentials{AccessToken: "token", RefreshToken: "refresh", ExpiresAt: "2999-01-01T00:00:00Z", ClientID: cliClientID, UserID: "user"}); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if exit := Main(test.args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
			}
			if calls != 1 || gotURI != test.requestURI || gotBody != test.body {
				t.Fatalf("got %d requests, URI %q, body %q; want one request to %q with body %q", calls, gotURI, gotBody, test.requestURI, test.body)
			}
			config, err := readConfig()
			if err != nil {
				t.Fatal(err)
			}
			if config.DefaultWorkspace == nil || config.DefaultWorkspace.ID != "workspace-1" {
				t.Fatalf("saved workspace changed: %+v", config.DefaultWorkspace)
			}
		})
	}
}

func TestWithWorkspaceReplacesExistingQueryParam(t *testing.T) {
	ws := "11111111-1111-4111-8111-111111111111"
	got := withWorkspace("/v1/reviews?workspaceId=other&pageSize=5", &ws)
	want := "/v1/reviews?pageSize=5&workspaceId=" + ws
	if got != want {
		t.Fatalf("withWorkspace = %q, want %q", got, want)
	}
}

func TestAliasOwnerDefaultsFollowWorkspaceContext(t *testing.T) {
	const personalID = "11111111-1111-4111-8111-111111111111"
	const workspaceID = "22222222-2222-4222-8222-222222222222"
	for _, test := range []struct {
		name      string
		token     string
		args      []string
		wantOwner string
		hasOwner  bool
	}{
		{
			name:      "saved workspace uses workspace ID",
			args:      []string{"playbook", "alias", "set", "pb-1", "ops", "--idempotency-key", personalID},
			wantOwner: workspaceID,
			hasOwner:  true,
		},
		{
			name:      "explicit personal workspace uses personal AccountID",
			args:      []string{"--workspace", "null", "playbook", "alias", "delete", "ops", "--yes", "--idempotency-key", personalID},
			wantOwner: personalID,
			hasOwner:  true,
		},
		{
			name:     "EPISMO_TOKEN without workspace omits ownerId for server resolution",
			token:    "test-token",
			args:     []string{"playbook", "alias", "set", "pb-1", "ops", "--idempotency-key", personalID},
			hasOwner: false,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				_, _ = io.WriteString(w, `{}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			t.Setenv("EPISMO_WORKSPACE", "")
			t.Setenv("EPISMO_TOKEN", test.token)
			if err := writeConfig(cliConfig{DefaultWorkspace: &savedWorkspace{ID: workspaceID, Handle: "acme"}}); err != nil {
				t.Fatal(err)
			}
			if err := writeCredentials(storedCredentials{AccessToken: "token", RefreshToken: "refresh", ExpiresAt: "2999-01-01T00:00:00Z", ClientID: cliClientID, UserID: personalID, AccountID: personalID}); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if exit := Main(test.args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
			}
			gotOwner, present := body["ownerId"]
			if present != test.hasOwner {
				t.Fatalf("ownerId present = %v (%v), want %v (body=%v)", present, gotOwner, test.hasOwner, body)
			}
			if test.hasOwner && gotOwner != test.wantOwner {
				t.Fatalf("ownerId = %v, want %q", gotOwner, test.wantOwner)
			}
		})
	}
}

func TestSearchConvenienceArgumentPreservesOptionValues(t *testing.T) {
	cmd := playbookCommands()[0]
	for _, args := range [][]string{
		{"--category", "learning"},
		{"--assigned-to", "user-1", "onboarding"},
		{"--category=learning", "-q", "onboarding"},
	} {
		normalized := normalizeConvenienceArgs(cmd, args)
		if _, err := parseInvocation(cmd, normalized, strings.NewReader("")); err != nil {
			t.Fatalf("args = %v, normalized = %v, err = %v", args, normalized, err)
		}
	}
}

func TestDryRunDoesNotCallAPIForAnyMutationClass(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Fatal("API should not be called") }))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	tests := [][]string{
		{"case", "source", "link", "case-1", "--url", "https://acme.slack.com/archives/C1/p1234567890123456", "--dry-run"},
		{"case", "source", "unlink", "case-1", "source-1", "--dry-run"},
		{"case", "source", "refresh", "case-1", "source-1", "--dry-run"},
		{"playbook", "archive", "playbook-1", "--dry-run"},                                          // dangerous API mutation
		{"playbook", "create", "--definition", `{"title":"Preview","checkpoints":[]}`, "--dry-run"}, // non-dangerous idempotent API mutation
		{"playbook", "draft", "save", "playbook-1", "--definition", `{"title":"Draft","checkpoints":[]}`, "--dry-run"},
		{"team", "create", "--name", "Preview", "--dry-run"},   // API mutation without idempotency support
		{"workspace", "use", "acme", "--dry-run"},              // local mutation that normally resolves remote state
		{"login", "--email", "owner@example.com", "--dry-run"}, // auth and local credential mutation
	}
	for _, args := range tests {
		var stdout, stderr bytes.Buffer
		if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
			t.Fatalf("args=%v exit=%d stderr=%s", args, exit, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"dryRun": true`) {
			t.Fatalf("args=%v stdout=%s", args, stdout.String())
		}
	}
}

func TestDryRunRejectsReadOnlyCommands(t *testing.T) {
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	for _, args := range [][]string{
		{"playbook", "list", "--dry-run"},
		{"playbook", "list", "--dry-run", "--help"},
		{"playbook", "list", "--dry-run", "--schema"},
		{"docs", "playbook", "create", "--dry-run"},
	} {
		var stdout, stderr bytes.Buffer
		exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr)
		if exit != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"code":"DRY_RUN_NOT_SUPPORTED"`) {
			t.Fatalf("args=%v exit=%d stdout=%s stderr=%s", args, exit, stdout.String(), stderr.String())
		}
	}
}

func TestEveryCommandHasExpectedDryRunSupport(t *testing.T) {
	want := map[string]bool{
		"login": true, "logout": true,
		"memory create": true, "memory update": true, "memory delete": true, "finding delete": true,
		"workspace use": true, "workspace clear": true, "workspace create": true, "workspace checkout": true, "workspace update": true,
		"workspace member upsert": true, "workspace member invite": true, "workspace member delete": true, "workspace member handover": true, "workspace invitation revoke": true,
		"team invite": true, "team invitation revoke": true, "team invitation accept": true, "team disconnect": true,
		"team create": true, "team update": true, "team member add": true, "team member update": true, "team member delete": true,
		"credit checkout": true, "token create": true, "token revoke": true,
		"playbook copy": true, "playbook create": true, "playbook version archive": true, "playbook version publish": true,
		"playbook draft save": true, "playbook draft discard": true, "playbook draft publish": true,
		"playbook access set": true, "playbook transfer": true, "playbook archive": true, "playbook restore": true, "playbook assign": true, "playbook share": true,
		"playbook alias set": true, "playbook alias delete": true,
		"case start": true, "case transfer": true, "case access set": true, "case share": true, "case assign": true, "case update": true, "case handoff create": true, "case handoff": true, "case handoff remove": true, "case handoff delete": true, "case close": true, "case reopen": true, "case archive": true, "case restore": true, "case delete": true,
		"case source link": true, "case source unlink": true, "case source refresh": true,
		"review feedback create": true, "review feedback delete": true,
		"review run": true, "review job create": true, "review job cancel": true, "review act": true, "review schedule set": true, "review schedule delete": true, "review watch set": true,
		"review delete": true, "file delete": true,
		"case task create": true, "case task update": true, "case task set status": true, "case record append": true, "case record update": true, "case record delete": true,
		"record append": true, "record update": true, "record delete": true, "task create": true,
		"task update": true, "task set status": true,
		"playbook suggestion create": true, "playbook suggestion update": true, "playbook suggestion resolve": true,
		"suggestion create": true, "suggestion update": true, "suggestion resolve": true,
	}
	for _, cmd := range buildCommands() {
		if cmd.Safety.DryRun != want[cmd.Path] {
			t.Errorf("%s Safety.DryRun=%v, want %v", cmd.Path, cmd.Safety.DryRun, want[cmd.Path])
		}
		delete(want, cmd.Path)
	}
	if len(want) != 0 {
		t.Fatalf("unknown expected commands: %#v", want)
	}
}

func TestGlobalBooleanOptionsAcceptExplicitValues(t *testing.T) {
	remaining, options, err := extractGlobalOptions([]string{"--yes=false", "--dry-run=true", "--quiet=false", "--schema=false", "playbook", "list"})
	if err != nil {
		t.Fatal(err)
	}
	if options.Yes || !options.DryRun || options.Quiet || options.Schema {
		t.Fatalf("options = %#v", options)
	}
	if got := strings.Join(remaining, " "); got != "playbook list" {
		t.Fatalf("remaining = %q", got)
	}
	if _, _, err := extractGlobalOptions([]string{"--yes=maybe", "playbook", "list"}); errorCode(err) != "INVALID_ARGUMENT" {
		t.Fatalf("error = %v", err)
	}
}

func TestGlobalOptionValidationUsesDiagnosticFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"--diagnostic-format", "human", "--output", "xml", "playbook", "list"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 1 {
		t.Fatalf("exit = %d", exit)
	}
	if stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "error: Invalid --output value.") {
		t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestDryRunValidatesPayload(t *testing.T) {
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"task", "set", "status", "task-1", "--lock-version", "1", "--dry-run"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 1 || !strings.Contains(stderr.String(), `"code":"MISSING_OPTION_VALUE"`) || stdout.Len() != 0 {
		t.Fatalf("exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
}

func TestCompletionAndDocs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"completion", "bash"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), "complete -F") {
		t.Fatalf("completion exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"docs", "playbook", "search"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), "Usage: epismo playbook search") {
		t.Fatalf("docs exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"docs", "playbook", "search", "--help"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), "Usage: epismo playbook search") {
		t.Fatalf("docs command help exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"docs", "--help"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), "Usage: epismo docs") || stderr.Len() != 0 {
		t.Fatalf("docs help exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"docs", "does-not-exist"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), `"code":"UNKNOWN_COMMAND"`) {
		t.Fatalf("invalid docs exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
}

func TestSchemaGlobalOptionMayPrecedeCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"--schema", "playbook", "list"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit=%d stdout=%s stderr=%s", exit, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), `"command": "playbook list"`) {
		t.Fatalf("stdout = %s", stdout.String())
	}
}

func TestHumanDiagnosticFormatDoesNotRequireTTY(t *testing.T) {
	var stderr bytes.Buffer
	a := &app{stderr: &stderr, options: globalOptions{DiagnosticFormat: "human"}}
	a.event("warning", "TEST_WARNING", "Readable warning.", nil)
	if stderr.String() != "Readable warning.\n" {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestHumanDiagnosticsIncludeDetails(t *testing.T) {
	var stderr bytes.Buffer
	a := &app{stderr: &stderr, options: globalOptions{DiagnosticFormat: "human"}}
	a.event("info", "BROWSER_FALLBACK_URL", "Open this URL if the browser did not open.", map[string]any{"url": "https://example.test/authorize"})
	if !strings.Contains(stderr.String(), "url: https://example.test/authorize") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}
