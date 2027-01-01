package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestBrowserCommandPassesURLWithoutAShell(t *testing.T) {
	target := "https://epismo.ai/oauth/authorize?response_type=code&client_id=epismo-cli&state=abc"
	for _, goos := range []string{"darwin", "windows", "linux"} {
		command := browserCommand(goos, target)
		// cmd.exe treats the URL's unquoted `&` as a command separator, which
		// truncates the authorization URL at the first parameter.
		if strings.EqualFold(filepath.Base(command.Path), "cmd") || strings.EqualFold(filepath.Base(command.Path), "cmd.exe") {
			t.Errorf("%s: browser command routes the URL through cmd.exe: %v", goos, command.Args)
		}
		found := false
		for _, argument := range command.Args {
			if argument == target {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: URL not passed as a single intact argument: %v", goos, command.Args)
		}
	}
}

// A parallel invocation can win the refresh race and revoke this process's
// refresh token; the loser must pick up the credentials the winner wrote.
func TestRefreshRaceAdoptsCredentialsWrittenByAnotherProcess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid refresh token"}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	expired := storedCredentials{AccessToken: "stale", RefreshToken: "revoked", ExpiresAt: "2000-01-01T00:00:00Z", ClientID: cliClientID, UserID: "user-1"}
	if err := writeCredentials(expired); err != nil {
		t.Fatal(err)
	}
	// Land after the final 800ms delay, in the window the old loop slept
	// through without ever re-reading.
	winner := make(chan struct{})
	go func() {
		defer close(winner)
		time.Sleep(900 * time.Millisecond)
		fresh := expired
		fresh.AccessToken = "refreshed-by-winner"
		fresh.RefreshToken = "rotated"
		fresh.ExpiresAt = "2999-01-01T00:00:00Z"
		if err := writeCredentials(fresh); err != nil {
			t.Errorf("winner write failed: %v", err)
		}
	}()
	defer func() { <-winner }()

	a := &app{version: "test", stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, client: newAPIClient("test")}
	auth, err := a.resolveAuthentication()
	if err != nil {
		t.Fatalf("resolveAuthentication = %v", err)
	}
	if auth.AccessToken != "refreshed-by-winner" {
		t.Fatalf("access token = %q, want the token written by the winning process", auth.AccessToken)
	}
}

func TestCommandSurface(t *testing.T) {
	expected := strings.Fields(`
		login logout whoami update completion doctor examples docs memory/list memory/create memory/update memory/delete memory/history finding/list finding/graph/get finding/delete
		workspace/list workspace/current workspace/use workspace/clear workspace/create workspace/checkout workspace/update workspace/member/list workspace/member/upsert workspace/member/invite workspace/member/delete workspace/member/handover workspace/invitation/revoke
		team/invite team/invitation/list team/invitation/revoke team/invitation/get team/invitation/accept team/disconnect team/list team/create team/update team/member/list team/member/add team/member/update team/member/delete
		access/invitation/get access/invitation/accept
		credit/balance credit/checkout token/create token/list token/revoke
		case/transfer case/start case/get case/list case/query case/view/list case/access/get case/access/set case/access/invite case/access/invitation/list case/access/invitation/revoke case/share case/assign case/update case/handoff/create case/handoff/remove case/handoff/graph/get case/handoff/candidates/list case/close case/reopen case/archive case/restore case/delete
		review/feedback/create review/feedback/list review/feedback/delete
		review/get review/list review/run review/job/create review/job/get review/job/cancel review/act review/schedule/get review/schedule/set review/schedule/delete review/watch/get review/watch/set
		review/delete file/upload file/download file/delete
		case/source/link case/source/unlink case/source/refresh case/source/get
		record/append record/list record/update record/delete
		task/create task/list task/get task/update task/set/status
		playbook/copy playbook/copies/list playbook/list playbook/resource/list playbook/transfer playbook/create playbook/get playbook/version/list playbook/version/get playbook/version/archive playbook/version/publish playbook/draft/get playbook/draft/save playbook/draft/discard playbook/draft/publish playbook/access/get playbook/access/set playbook/access/invite playbook/access/invitation/list playbook/access/invitation/revoke playbook/archive playbook/restore playbook/assign playbook/share playbook/alias/set playbook/alias/list playbook/alias/delete
		suggestion/create suggestion/get suggestion/list suggestion/update suggestion/resolve
	`)
	actual := make([]string, 0, len(buildCommands()))
	for _, command := range buildCommands() {
		actual = append(actual, strings.ReplaceAll(command.Path, " ", "/"))
	}
	sort.Strings(expected)
	sort.Strings(actual)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("command surface mismatch\nactual:   %v\nexpected: %v", actual, expected)
	}
}

func TestMemoryListRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if got := request.URL.RequestURI(); got != "/v1/memories?pageSize=20&query=handoff&spaceId=team-id" {
			t.Errorf("request path = %q", got)
		}
		if got := request.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization = %q", got)
		}
		_, _ = io.WriteString(w, `{"memories":[{"spaceId":"team-id","title":"Handoffs","content":"Review handoffs"}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	args := []string{"memory", "list", "--query", "handoff", "--space-id", "team-id", "--page-size", "20"}
	if code := Main(args, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Review handoffs") {
		t.Fatalf("missing memory in %s", stdout.String())
	}
}

func TestFindingCommandsUseScopedAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if got := request.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization = %q", got)
		}
		switch request.Method + " " + request.URL.RequestURI() {
		case "GET /v1/findings?pageSize=1&reviewId=run-id&spaceId=team-id":
			_, _ = io.WriteString(w, `{"findings":[{"id":"first-finding"}],"nextCursor":"page-2"}`)
		case "GET /v1/findings?cursor=page-2&pageSize=1&reviewId=run-id&spaceId=team-id":
			_, _ = io.WriteString(w, `{"findings":[{"id":"second-finding"}]}`)
		case "GET /v1/findings/graph?spaceId=team-id":
			_, _ = io.WriteString(w, `{"spaceId":"team-id","nodes":[{"id":"test-node"}],"edges":[],"findings":[]}`)
		case "DELETE /v1/findings/first-finding?spaceId=team-id":
			_, _ = io.WriteString(w, `{}`)
		default:
			t.Errorf("unexpected request: %s %s", request.Method, request.URL.RequestURI())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	for _, tc := range []struct {
		args   []string
		output []string
	}{
		{[]string{"finding", "list", "--review-id", "run-id", "--page-size", "1", "--all", "--limit", "2"}, []string{"first-finding", "second-finding"}},
		{[]string{"finding", "graph", "get"}, []string{"test-node"}},
		{[]string{"finding", "delete", "first-finding"}, nil},
	} {
		args := append(tc.args, "--space-id", "team-id")
		var stdout, stderr bytes.Buffer
		if code := Main(args, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("%v: exit = %d, stderr = %s", args, code, stderr.String())
		}
		for _, expected := range tc.output {
			if !strings.Contains(stdout.String(), expected) {
				t.Errorf("%v: missing %q in %s", args, expected, stdout.String())
			}
		}
	}
}

func TestPlaybookGetByAliasUsesOneRequest(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/v1/playbooks/@owner/example" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, `{"playbook":{"id":"example"}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if code := Main([]string{"playbook", "get", "@owner/example"}, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	if calls != 1 {
		t.Fatalf("requests = %d, want 1", calls)
	}
}

func TestPlaybookSearchRequest(t *testing.T) {
	var requestPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestPath = request.URL.RequestURI()
		if got := request.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization = %q", got)
		}
		if got := request.Header.Get("X-Epismo-Source"); got != "cli" {
			t.Errorf("source = %q", got)
		}
		if got := request.Header.Get("X-Epismo-Anonymous-Id"); !uuidPattern.MatchString(got) {
			t.Errorf("anonymous id = %q", got)
		}
		_, _ = io.WriteString(w, `{"playbooks":[{"createdAt":"2026-01-01T00:00:00Z","owner":{"accountId":"account-1"}}],"resourceBacklinks":[{"playbookId":"11111111-1111-4111-8111-111111111111","versionId":"22222222-2222-4222-8222-222222222222","kind":"cli","normalizedRef":"github:epismoai/cli","mentions":[{"stepId":"ABCD","stepIndex":1,"resourcePosition":0}]}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"playbook", "list", "--query", "@acme/demo", "--category", "learning", "--page-size", "20"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if requestPath != "/v1/playbooks?category=learning&pageSize=20&query=%40acme%2Fdemo" {
		t.Fatalf("request path = %q", requestPath)
	}
	if !strings.Contains(stdout.String(), `"createdAt"`) || !strings.Contains(stdout.String(), `"accountId"`) || strings.Contains(stdout.String(), `"created_at"`) || strings.Contains(stdout.String(), `"account_id"`) {
		t.Fatalf("stdout does not preserve camelCase recursively: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"resourceBacklinks"`) || !strings.Contains(stdout.String(), `"stepIndex"`) || !strings.Contains(stdout.String(), `"resourcePosition"`) {
		t.Fatalf("stdout does not preserve resource backlinks: %s", stdout.String())
	}
}

func TestCaseListSearchRequest(t *testing.T) {
	var requestPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestPath = request.URL.RequestURI()
		if got := request.Header.Get("Authorization"); got != "" {
			t.Errorf("anonymous case search sent authorization = %q", got)
		}
		_, _ = io.WriteString(w, `{"cases":[]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	if exitCode := Main([]string{"case", "list", "--query", "release rollback", "--status", "open"}, "test", strings.NewReader(""), &stdout, &stderr); exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if requestPath != "/v1/cases?query=release+rollback&status=open" {
		t.Fatalf("request path = %q", requestPath)
	}
}

func TestPlaybookResourceCommands(t *testing.T) {
	var requestPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestPath = request.URL.RequestURI()
		_, _ = io.WriteString(w, `{"resources":[]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"playbook", "resource", "list", "--kind", "cli", "--page-size", "20"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if requestPath != "/v1/playbook-resources?kind=cli&pageSize=20" {
		t.Fatalf("request path = %q", requestPath)
	}
}

func TestPlaybookAccessCommandsUsePublicTerminology(t *testing.T) {
	var method, requestPath string
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		method = request.Method
		requestPath = request.URL.Path
		_ = json.NewDecoder(request.Body).Decode(&body)
		_, _ = io.WriteString(w, `{"playbookId":"playbook-1","access":{"visibility":"public","grants":{"11111111-1111-4111-8111-111111111111":"viewer"}}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"playbook", "access", "set", "playbook-1", "--access", `{"visibility":"public","grants":{"11111111-1111-4111-8111-111111111111":"viewer","22222222-2222-4222-8222-222222222222":"editor"}}`, "--yes"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if method != http.MethodPut || requestPath != "/v1/playbooks/playbook-1/access" {
		t.Fatalf("request = %s %s", method, requestPath)
	}
	if _, exists := body["acl"]; exists {
		t.Fatalf("request exposed internal ACL terminology: %#v", body)
	}
	access, _ := body["access"].(map[string]any)
	if access["visibility"] != "public" {
		t.Fatalf("access = %#v", access)
	}
	grants, _ := access["grants"].(map[string]any)
	if len(grants) != 2 || grants["11111111-1111-4111-8111-111111111111"] != "viewer" || grants["22222222-2222-4222-8222-222222222222"] != "editor" {
		t.Fatalf("grants = %#v", grants)
	}
	if !strings.Contains(stdout.String(), "11111111-1111-4111-8111-111111111111") {
		t.Fatalf("output lost the grant UUID: %s", stdout.String())
	}
}

func TestChildCreateCommandsUseOwningResourcePaths(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		paths = append(paths, request.URL.Path)
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	commands := [][]string{
		{"task", "create", "case-1", "--request", `{"kind":"work","title":"Investigate"}`},
		{"record", "append", "case-1", "--request", `{"kind":"note"}`},
		{"suggestion", "create", "playbook-1", "--request", `{"baseVersionId":"version-1","title":"Improve","content":"Details"}`},
		{"playbook", "alias", "set", "playbook-1", "release", "--owner-id", "account-1"},
	}
	for _, args := range commands {
		var stdout, stderr bytes.Buffer
		if exitCode := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exitCode != 0 {
			t.Fatalf("args = %v, exit = %d, stderr = %s", args, exitCode, stderr.String())
		}
	}

	want := []string{
		"/v1/cases/case-1/tasks",
		"/v1/cases/case-1/records",
		"/v1/playbooks/playbook-1/suggestions",
		"/v1/aliases",
	}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths = %#v, want %#v", paths, want)
	}
}

func TestAliasCommandsUseAliasAPI(t *testing.T) {
	type observedRequest struct {
		method string
		uri    string
		body   map[string]any
	}
	var requests []observedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		observed := observedRequest{method: request.Method, uri: request.URL.RequestURI()}
		if request.Body != nil {
			_ = json.NewDecoder(request.Body).Decode(&observed.body)
		}
		requests = append(requests, observed)
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	commands := [][]string{
		{"playbook", "alias", "set", "playbook-1", "release", "--owner-id", "account-1", "--idempotency-key", "key-1"},
		{"playbook", "alias", "list", "playbook-1", "--owner-id", "account-1"},
		{"playbook", "alias", "delete", "release", "--owner-id", "account-1", "--idempotency-key", "key-2"},
	}
	for _, args := range commands {
		var stdout, stderr bytes.Buffer
		if exitCode := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exitCode != 0 {
			t.Fatalf("args = %v, exit = %d, stderr = %s", args, exitCode, stderr.String())
		}
	}

	if len(requests) != 3 {
		t.Fatalf("requests = %#v", requests)
	}
	if requests[0].method != http.MethodPut || requests[0].uri != "/v1/aliases" || requests[0].body["ownerId"] != "account-1" || requests[0].body["playbookId"] != "playbook-1" || requests[0].body["alias"] != "release" || requests[0].body["idempotencyKey"] != "key-1" {
		t.Errorf("set request = %#v", requests[0])
	}
	if requests[1].method != http.MethodGet || requests[1].uri != "/v1/aliases?ownerId=account-1&playbookId=playbook-1" {
		t.Errorf("get request = %#v", requests[1])
	}
	if requests[2].method != http.MethodDelete || requests[2].uri != "/v1/aliases/release" || requests[2].body["ownerId"] != "account-1" || requests[2].body["idempotencyKey"] != "key-2" {
		t.Errorf("delete request = %#v", requests[2])
	}
}

func TestPersonalAndParentScopedListsSetImplicitFilters(t *testing.T) {
	var requestURIs []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestURIs = append(requestURIs, request.URL.RequestURI())
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	commands := [][]string{
		{"task", "list"},
		{"suggestion", "list"},
		{"suggestion", "list", "--view", "inbox"},
		{"task", "list", "--case-id", "case-1"},
		{"record", "list", "case-1"},
		{"suggestion", "list", "--playbook-id", "playbook-1"},
		{"suggestion", "list", "--playbook-id", "playbook-1", "--view", "inbox"},
	}
	for _, args := range commands {
		var stdout, stderr bytes.Buffer
		if exitCode := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exitCode != 0 {
			t.Fatalf("args = %v, exit = %d, stderr = %s", args, exitCode, stderr.String())
		}
	}

	want := []string{
		"/v1/tasks?assignedTo=me",
		"/v1/suggestions?authorId=me",
		"/v1/suggestions?view=inbox",
		"/v1/tasks?caseId=case-1",
		"/v1/cases/case-1/records?order=desc",
		"/v1/suggestions?playbookId=playbook-1",
		"/v1/suggestions?playbookId=playbook-1&view=inbox",
	}
	if !reflect.DeepEqual(requestURIs, want) {
		t.Fatalf("request URIs = %#v, want %#v", requestURIs, want)
	}
}

func TestMutationMergesInputAndExplicitFlags(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.RequestURI() != "/v1/cases/case-1/close" {
			t.Errorf("path = %q", request.URL.RequestURI())
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, `{"closed":true}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"case", "close", "case-1", "--request", `{"status":"cancelled","expectedLockVersion":2,"extra":"kept"}`, "--status", "completed", "--lock-version", "3"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if body["status"] != "completed" || body["extra"] != "kept" || body["expectedLockVersion"] != float64(3) {
		t.Fatalf("body = %#v", body)
	}
	if key, _ := body["idempotencyKey"].(string); key == "" {
		t.Fatalf("idempotency key missing: %#v", body)
	}
}

func TestUnsupportedOperationsDoNotAdvertiseIdempotency(t *testing.T) {
	commands := []*command{
		workspaceCreateCommand(),
		teamCreateCommand(),
		creditCheckoutCommand(),
		tokenCreateCommand(),
	}
	for _, cmd := range commands {
		if cmd.Safety.IdempotencyKey {
			t.Errorf("%s unexpectedly marked as an idempotent mutation", cmd.Path)
		}
		for _, option := range baseOptions(cmd) {
			if option.Field == "idempotencyKey" {
				t.Errorf("%s unexpectedly exposes %s", cmd.Path, option.Name)
			}
		}
	}
}

func TestTokenCreateReadsWorkspaceFromInput(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.RequestURI() != "/v1/cli/tokens" {
			t.Errorf("path = %q", request.URL.RequestURI())
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"token", "create", "--request", `{"workspaceId":"workspace-from-input"}`}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if !reflect.DeepEqual(body, map[string]any{"workspaceId": "workspace-from-input"}) {
		t.Fatalf("body = %#v", body)
	}
}

func TestTeamMemberMutationSupportsWorkspaceScopedToken(t *testing.T) {
	var requestURIs []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestURIs = append(requestURIs, request.URL.RequestURI())
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "workspace-scoped-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	for _, args := range [][]string{
		{"team", "member", "add", "team-1", "user-1"},
		{"team", "member", "delete", "team-1", "user-1", "--workspace-id", "workspace-1"},
	} {
		var stdout, stderr bytes.Buffer
		if exitCode := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exitCode != 0 {
			t.Fatalf("args = %v, exit = %d, stderr = %s", args, exitCode, stderr.String())
		}
	}
	want := []string{
		"/v1/teams/team-1/members",
		"/v1/teams/team-1/members?userIds=user-1&workspaceId=workspace-1",
	}
	if !reflect.DeepEqual(requestURIs, want) {
		t.Fatalf("request URIs = %#v, want %#v", requestURIs, want)
	}
}

func TestRequiredFieldsCanComeFromInputFile(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, `{"case":{}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	inputPath := filepath.Join(t.TempDir(), "request.json")
	if err := os.WriteFile(inputPath, []byte(`{"expectedLockVersion":2,"status":"completed"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"case", "close", "case-1", "--request", "@" + inputPath}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if body["expectedLockVersion"] != float64(2) || body["status"] != "completed" {
		t.Fatalf("body = %#v", body)
	}
	stdout.Reset()
	stderr.Reset()
	exitCode = Main([]string{"case", "close", "case-1", "--request", `{"status":"completed"}`}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 1 || !strings.Contains(stderr.String(), `"code":"MISSING_OPTION_VALUE"`) {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
}

func TestDraftSavePreservesBaseRevisionFromInput(t *testing.T) {
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, `{"draft":{}}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"playbook", "draft", "save", "playbook-1", "--request", `{"baseRevision":7,"definition":{"schemaVersion":1,"title":"Draft"}}`}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if body["baseRevision"] != float64(7) {
		t.Fatalf("body = %#v", body)
	}
	stdout.Reset()
	stderr.Reset()
	exitCode = Main([]string{"playbook", "draft", "save", "playbook-1", "--request", `{"definition":{"schemaVersion":1,"title":"Draft"}}`}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("default exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if body["baseRevision"] != float64(0) {
		t.Fatalf("default body = %#v", body)
	}
}

func TestCaseRecordListPreservesOrderFromInput(t *testing.T) {
	var requestURI string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestURI = request.URL.RequestURI()
		_, _ = io.WriteString(w, `{"records":[]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	exitCode := Main([]string{"record", "list", "case-1", "--request", `{"order":"asc"}`}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if requestURI != "/v1/cases/case-1/records?order=asc" {
		t.Fatalf("request URI = %q", requestURI)
	}
	stdout.Reset()
	stderr.Reset()
	exitCode = Main([]string{"record", "list", "case-1"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("default exit = %d, stderr = %s", exitCode, stderr.String())
	}
	if requestURI != "/v1/cases/case-1/records?order=desc" {
		t.Fatalf("default request URI = %q", requestURI)
	}
}

func TestWorkspaceCreateIsNotScoped(t *testing.T) {
	var requestURI string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestURI = request.URL.RequestURI()
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	configDirectory := t.TempDir()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_CONFIG_DIR", configDirectory)
	t.Setenv("EPISMO_TOKEN", "")
	if err := writeConfig(cliConfig{DefaultWorkspace: &savedWorkspace{ID: "workspace-1", Handle: "team"}}); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONAtomic(credentialsPath(), storedCredentials{AccessToken: "token", RefreshToken: "refresh", ExpiresAt: "2999-01-01T00:00:00Z", ClientID: cliClientID, UserID: "user"}); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"workspace", "create", "--handle", "new-team"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
	if requestURI != "/v1/workspaces" {
		t.Fatalf("request URI = %q", requestURI)
	}
}

func TestWorkspaceCreateKeepsCheckoutFailureDomainSpecific(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/workspaces":
			_, _ = io.WriteString(w, `{"workspace":{"id":"workspace-1","handle":"team"}}`)
		case "/v1/workspaces/workspace-1/checkout":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":"checkout_unavailable"}`)
		default:
			t.Errorf("unexpected path = %q", request.URL.Path)
		}
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	t.Setenv("EPISMO_TOKEN", "test-token")

	var stdout, stderr bytes.Buffer
	exit := Main([]string{"workspace", "create", "--handle", "team"}, "test", strings.NewReader(""), &stdout, &stderr)
	var response map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		t.Fatalf("stdout is not JSON: %s: %v", stdout.String(), err)
	}
	checkoutError, _ := response["checkoutError"].(map[string]any)
	_, hasTopLevelHint := response["hint"]
	_, hasPartialStatus := response["partialSuccess"]
	if exit != 0 || !strings.HasPrefix(stringField(checkoutError, "hint"), "Retry with") || hasTopLevelHint || hasPartialStatus {
		t.Fatalf("exit = %d, stdout = %s, stderr = %s", exit, stdout.String(), stderr.String())
	}
}

func TestWorkspaceSelectionLifecycle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/workspaces" {
			t.Errorf("unexpected path = %q", request.URL.Path)
		}
		_, _ = io.WriteString(w, `{"workspaces":[{"id":"workspace-1","handle":"team","accountId":"account-1","role":"admin"}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	if err := writeCredentials(storedCredentials{AccessToken: "access", RefreshToken: "refresh", ExpiresAt: "2999-01-01T00:00:00Z", ClientID: cliClientID, UserID: "user"}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"workspace", "use", "workspace-1"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("use exit = %d, stderr = %s", exit, stderr.String())
	}
	config, err := readConfig()
	if err != nil || config.DefaultWorkspace == nil || config.DefaultWorkspace.ID != "workspace-1" || config.DefaultWorkspace.Handle != "team" || config.DefaultWorkspace.AccountID != "account-1" || config.DefaultWorkspace.Role != "admin" {
		t.Fatalf("config after use = %#v, err = %v", config, err)
	}

	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"workspace", "current"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), `"id": "workspace-1"`) || !strings.Contains(stdout.String(), `"source": "local_config"`) {
		t.Fatalf("current exit = %d, stdout = %s, stderr = %s", exit, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if exit := Main([]string{"workspace", "clear"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || !strings.Contains(stdout.String(), `"cleared": true`) || !strings.Contains(stdout.String(), `"previousWorkspace"`) || !strings.Contains(stdout.String(), `"accountId": "account-1"`) {
		t.Fatalf("clear exit = %d, stdout = %s, stderr = %s", exit, stdout.String(), stderr.String())
	}
	config, err = readConfig()
	if err != nil || config.DefaultWorkspace != nil {
		t.Fatalf("config after clear = %#v, err = %v", config, err)
	}
}

func TestWorkspaceUseRejectsInaccessibleWorkspace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"workspaces":[]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"workspace", "use", "missing"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 1 || !strings.Contains(stderr.String(), `"code":"WORKSPACE_NOT_FOUND"`) {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
}

func TestHTTPErrorIsStructured(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":"slow down","details":[{"path":["quantity"],"message":"too small"}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"credit", "balance"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 1 || !strings.Contains(stderr.String(), `"code":"RATE_LIMITED"`) || !strings.Contains(stderr.String(), `"retryAfter":"10"`) || !strings.Contains(stderr.String(), `"apiDetails"`) || !strings.Contains(stderr.String(), `"quantity"`) {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
}

func TestEnvironmentTokenIgnoresMalformedConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/oauth/userinfo":
			_, _ = io.WriteString(w, `{"sub":"user-1","email":"user@example.com"}`)
		case "/v1/workspaces":
			_, _ = io.WriteString(w, `{"workspaces":[]}`)
		case "/v1/credits":
			_, _ = io.WriteString(w, `{"balance":0,"shortfall":0}`)
		default:
			t.Errorf("unexpected path = %q", request.URL.Path)
		}
	}))
	defer server.Close()
	configDirectory := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDirectory, "config"), []byte(`not-json`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "environment-token")
	t.Setenv("EPISMO_CONFIG_DIR", configDirectory)

	for _, args := range [][]string{{"workspace", "list"}, {"whoami"}, {"credit", "balance"}} {
		var stdout, stderr bytes.Buffer
		if exit := Main(args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
			t.Fatalf("args = %v, exit = %d, stderr = %s", args, exit, stderr.String())
		}
	}
}

func TestPaymentRequiredError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		w.WriteHeader(http.StatusPaymentRequired)
		_, _ = io.WriteString(w, `{"error":"Insufficient credits."}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := Main([]string{"credit", "balance"}, "test", strings.NewReader(""), &stdout, &stderr)
	if exit != 1 || !strings.Contains(stderr.String(), `"code":"PAYMENT_REQUIRED"`) {
		t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
	}
}

func TestConfigPermissionsAndCompatibility(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("EPISMO_CONFIG_DIR", directory)
	legacy := []byte(`{"defaultWorkspace":{"id":" ws-1 ","handle":" team ","accountId":" account-1 ","role":"admin"},"lastLoginEmail":" User@Example.com "}`)
	if err := os.WriteFile(filepath.Join(directory, "config"), legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config.DefaultWorkspace.ID != "ws-1" || config.DefaultWorkspace.Handle != "team" || config.LastLoginEmail != "User@Example.com" {
		t.Fatalf("config = %#v", config)
	}
	if err := writeCredentials(storedCredentials{AccessToken: "a", RefreshToken: "r", ExpiresAt: "2999-01-01T00:00:00Z", ClientID: cliClientID, UserID: "u"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(credentialsPath())
	if err != nil {
		t.Fatal(err)
	}
	// Windows reports synthesized Unix permission bits; access is governed by
	// the ACL inherited from the user's profile directory instead.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("credentials permissions = %o", info.Mode().Perm())
	}
}

func TestParseJSONRejectsTrailingData(t *testing.T) {
	for _, input := range []string{`{"title":"x"} trailing`, `{"title":"x"} {"title":"y"}`} {
		if _, err := parseJSON([]byte(input), "--request"); err == nil {
			t.Fatalf("parseJSON(%q) accepted trailing data", input)
		}
	}
}

func TestConvenienceAliases(t *testing.T) {
	var requestedPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		requestedPath = request.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	tests := []struct {
		args     []string
		wantPath string
	}{
		{[]string{"task", "create", "case-123", "--title", "test", "--kind", "work"}, "/v1/cases/case-123/tasks"},
		{[]string{"task", "create", "--case-id", "case-123", "--title", "test", "--kind", "work"}, "/v1/cases/case-123/tasks"},
		{[]string{"record", "append", "case-123", "--content", "note", "--kind", "note"}, "/v1/cases/case-123/records"},
		{[]string{"record", "append", "--case-id", "case-123", "--content", "note", "--kind", "note"}, "/v1/cases/case-123/records"},
		{[]string{"record", "list", "case-123"}, "/v1/cases/case-123/records"},
		{[]string{"record", "list", "--case-id", "case-123"}, "/v1/cases/case-123/records"},
		{[]string{"record", "update", "record-123", "--content", "edited"}, "/v1/records/record-123"},
		{[]string{"record", "delete", "record-123"}, "/v1/records/record-123"},
		{[]string{"suggestion", "create", "pb-123", "--title", "sug", "--base-version-id", "version-1", "--content", "proposal"}, "/v1/playbooks/pb-123/suggestions"},
		{[]string{"suggestion", "create", "--playbook-id", "pb-123", "--title", "sug", "--base-version-id", "version-1", "--content", "proposal"}, "/v1/playbooks/pb-123/suggestions"},
	}

	for _, tt := range tests {
		requestedPath = ""
		var stdout, stderr bytes.Buffer
		exit := Main(tt.args, "test", strings.NewReader(""), &stdout, &stderr)
		if exit != 0 || requestedPath != tt.wantPath {
			t.Errorf("args=%v exit=%d path=%q, want %q; stderr=%s", tt.args, exit, requestedPath, tt.wantPath, stderr.String())
		}
	}
}

func TestPublicCaseReadsWithoutLogin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		path     string
		response string
	}{
		{"records", []string{"record", "list", "case-1", "--scope", "self", "--cursor", "older"}, "/v1/cases/case-1/records?cursor=older&order=desc&scope=self", `{"records":[]}`},
		{"handoffs", []string{"case", "handoff", "graph", "get", "case-1", "--scope", "neighbors"}, "/v1/cases/case-1/handoff-graph?scope=neighbors", `{"graph":{"cases":[],"handoffs":[]}}`},
		{"list", []string{"case", "list", "--playbook-id", "playbook-1"}, "/v1/cases?playbookId=playbook-1", `{"cases":[]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				calls++
				if got := request.URL.RequestURI(); got != tc.path {
					t.Errorf("path = %q, want %q", got, tc.path)
				}
				if got := request.Header.Get("Authorization"); got != "" {
					t.Errorf("authorization = %q", got)
				}
				if got := request.Header.Get("X-Epismo-Anonymous-Id"); !uuidPattern.MatchString(got) {
					t.Errorf("anonymous id = %q", got)
				}
				_, _ = io.WriteString(w, tc.response)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "")
			t.Setenv("EPISMO_WORKSPACE", "")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			var stdout, stderr bytes.Buffer
			if code := Main(tc.args, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
				t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
			}
			if calls != 1 {
				t.Fatalf("requests = %d, want 1", calls)
			}
		})
	}
}

func TestSourceCommandsSendAuthenticatedRequests(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		method string
		path   string
		body   map[string]any
	}{
		{"link", []string{"case", "source", "link", "case-id", "--url", "https://acme.slack.com/archives/C1/p1234567890123456", "--idempotency-key", "retry-key"}, http.MethodPost, "/v1/cases/case-id/sources", map[string]any{"url": "https://acme.slack.com/archives/C1/p1234567890123456", "idempotencyKey": "retry-key"}},
		{"discord link", []string{"case", "source", "link", "case-id", "--url", "https://discord.com/channels/123/456/789", "--idempotency-key", "retry-key"}, http.MethodPost, "/v1/cases/case-id/sources", map[string]any{"url": "https://discord.com/channels/123/456/789", "idempotencyKey": "retry-key"}},
		{"unlink", []string{"case", "source", "unlink", "case-id", "source-id", "--idempotency-key", "retry-key"}, http.MethodDelete, "/v1/cases/case-id/sources/source-id", map[string]any{"idempotencyKey": "retry-key"}},
		{"refresh", []string{"case", "source", "refresh", "case-id", "source-id", "--idempotency-key", "retry-key"}, http.MethodPost, "/v1/cases/case-id/sources/source-id/refresh", map[string]any{"idempotencyKey": "retry-key"}},
		{"get", []string{"case", "source", "get", "case-id", "source-id"}, http.MethodGet, "/v1/cases/case-id/sources/source-id", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet && r.URL.Path == "/v1/workspaces" {
					_, _ = io.WriteString(w, `{"workspaces":[{"id":"11111111-1111-4111-8111-111111111111","handle":"acme"}]}`)
					return
				}
				called = true
				if r.Method != tc.method || r.URL.Path != tc.path {
					t.Errorf("request = %s %s, want %s %s", r.Method, r.URL.Path, tc.method, tc.path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
					t.Errorf("authorization = %q", got)
				}
				if got := r.URL.Query().Get("workspaceId"); got != "11111111-1111-4111-8111-111111111111" {
					t.Errorf("workspace = %q", got)
				}
				if tc.body != nil {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						return
					}
					if !reflect.DeepEqual(body, tc.body) {
						t.Errorf("body = %#v, want %#v", body, tc.body)
					}
				} else if body, _ := io.ReadAll(r.Body); len(body) != 0 {
					t.Errorf("unexpected GET body: %s", body)
				}
				_, _ = io.WriteString(w, `{"source":{"id":"source-id","snapshot":{"capturedAt":"2026-10-05T00:00:00Z"}}}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_WORKSPACE", "11111111-1111-4111-8111-111111111111")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			var stdout, stderr bytes.Buffer
			if code := Main(tc.args, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
				t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
			}
			if !called || !strings.Contains(stdout.String(), `"capturedAt"`) {
				t.Fatalf("request sent = %v, stdout = %s", called, stdout.String())
			}
		})
	}
}

func TestTaskStatusCommandsUseExplicitResults(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if r.URL.Path != "/v1/tasks/task-1/status" {
				t.Errorf("path = %s", r.URL.Path)
			}
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
		} else {
			got = map[string]any{"status": r.URL.Query().Get("status")}
		}
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	for _, state := range []string{"open", "completed", "cancelled", "approved", "rejected"} {
		for _, args := range [][]string{
			{"task", "set", "status", "task-1", "--status", state, "--lock-version", "2"},
			{"task", "list", "--status", state},
			{"task", "list", "--case-id", "case-1", "--status", state},
		} {
			var out, errOut bytes.Buffer
			if code := Main(args, "test", strings.NewReader(""), &out, &errOut); code != 0 {
				t.Fatalf("%v: %s", args, errOut.String())
			}
			if got["status"] != state {
				t.Fatalf("request = %#v", got)
			}
			if _, ok := got["outcome"]; ok {
				t.Fatalf("legacy outcome sent: %#v", got)
			}
		}
	}
	var out, errOut bytes.Buffer
	if code := Main([]string{"task", "set", "status", "task-1", "--status", "closed", "--lock-version", "2"}, "test", strings.NewReader(""), &out, &errOut); code == 0 {
		t.Fatal("legacy closed status accepted")
	}
}

func TestQuerySavedCaseView(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/case-views":
			io.WriteString(w, `{"views":[{"id":"view-id","name":"Pipeline","query":{"closedPeriod":"30"}}]}`)
		case "POST /v1/cases/query":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if !reflect.DeepEqual(body, map[string]any{"viewId": "view-id", "spaceIds": []any{"me", "team-id"}}) && !reflect.DeepEqual(body, map[string]any{"query": map[string]any{"closedPeriod": "30"}, "page": "1", "groupBySpace": true}) {
				t.Errorf("unexpected query: %v", body)
			}
			io.WriteString(w, `{"cases":[],"total":0}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Main(args, "test", strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("%v: %s", args, stderr.String())
		}
		return stdout.String()
	}
	var result struct {
		Views []struct {
			Id    string
			Query json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(run("case", "view", "list")), &result); err != nil || len(result.Views) != 1 {
		t.Fatalf("views: %v, %v", result, err)
	}
	view := result.Views[0]
	run("case", "query", "--view-id", view.Id, "--space-ids", "me,team-id")
	run("case", "query", "--query", string(view.Query), "--page", "1", "--group-by-space")
}
