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
	"strings"
	"testing"
)

func TestRequestJSONMatchesReviewResourceFlags(t *testing.T) {
	tests := []struct {
		name, method, path, query, body string
		args                            []string
	}{
		{"memory create", "POST", "/v1/memories", "", `{"content":"note","scopeId":"scope-1"}`, []string{"memory", "create", "--request", `{"content":"note","scopeId":"scope-1"}`}},
		{"memory update", "PATCH", "/v1/memories/memory-1", "", `{"content":"note","lockVersion":3,"scopeId":"flag-scope"}`, []string{"memory", "update", "memory-1", "--request", `{"content":"note","lockVersion":3,"scopeId":"json-scope"}`, "--scope-id", "flag-scope"}},
		{"finding list", "GET", "/v1/findings", "pageSize=5&reviewId=review-1&scopeId=scope-1", "", []string{"finding", "list", "--request", `{"scopeId":"scope-1","reviewId":"review-1","pageSize":5}`}},
		{"finding review ID", "GET", "/v1/findings", "reviewId=review-1", "", []string{"finding", "list", "--review-id", "review-1"}},
		{"finding review ID from JSON", "GET", "/v1/findings", "reviewId=review-1", "", []string{"finding", "list", "--request", `{"reviewId":"review-1"}`}},
		{"finding flag overrides JSON", "GET", "/v1/findings", "reviewId=flag-review", "", []string{"finding", "list", "--request", `{"reviewId":"json-review"}`, "--review-id", "flag-review"}},
		{"suggestion author", "GET", "/v1/suggestions", "authorId=specified&playbookId=playbook-1", "", []string{"suggestion", "list", "--request", `{"playbookId":"playbook-1","authorId":"specified"}`}},
		{"suggestion inbox", "GET", "/v1/suggestions", "view=inbox", "", []string{"suggestion", "list", "--request", `{"view":"inbox"}`}},
		{"suggestion default", "GET", "/v1/suggestions", "authorId=me", "", []string{"suggestion", "list"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != test.method || r.URL.Path != test.path || r.URL.RawQuery != test.query {
					t.Errorf("received %s %s", r.Method, r.URL.RequestURI())
				}
				if test.body != "" {
					var got, want map[string]any
					if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
						t.Error(err)
					}
					if err := json.Unmarshal([]byte(test.body), &want); err != nil {
						t.Error(err)
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("body = %#v, want %#v", got, want)
					}
				}
				_, _ = io.WriteString(w, `{}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_WORKSPACE", "")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
			var stdout, stderr bytes.Buffer
			if exit := Main(test.args, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 || calls != 1 {
				t.Fatalf("exit = %d, calls = %d, stderr = %s", exit, calls, stderr.String())
			}
		})
	}
}

func TestInvalidSelectorsFailBeforeSendingRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("invalid input sent a request to %s", r.URL.RequestURI())
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	for _, test := range []struct {
		args []string
		code string
	}{
		{[]string{"task", "list", "--request", `{"assignedTo":123}`}, "INVALID_INPUT"},
		{[]string{"task", "list", "--assigned-to= "}, "INVALID_INPUT"},
		{[]string{"suggestion", "list", "--request", `{"authorId":123}`}, "INVALID_INPUT"},
		{[]string{"suggestion", "list", "--request", `{"playbookId":null}`}, "INVALID_INPUT"},
	} {
		var stdout, stderr bytes.Buffer
		if exit := Main(test.args, "test", strings.NewReader(""), &stdout, &stderr); exit == 0 || !strings.Contains(stderr.String(), test.code) {
			t.Errorf("%v: exit = %d, stderr = %s", test.args, exit, stderr.String())
		}
	}
}

func TestAllPaginationAndJQProjection(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("cursor") == "" {
			_, _ = io.WriteString(w, `{"playbooks":[{"id":"one"}],"nextCursor":"two"}`)
			return
		}
		_, _ = io.WriteString(w, `{"playbooks":[{"id":"two"}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"playbook", "list", "--all", "--jq", ".playbooks[] | .id"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
	}
	if calls != 2 || !strings.Contains(stdout.String(), `"one"`) || !strings.Contains(stdout.String(), `"two"`) {
		t.Fatalf("calls=%d stdout=%s", calls, stdout.String())
	}
}

func TestPublicPlaybookListWorksBeforeLoginWithStableAnonymousID(t *testing.T) {
	var anonymousIDs []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if authorization := request.Header.Get("Authorization"); authorization != "" {
			t.Errorf("anonymous list sent authorization = %q", authorization)
		}
		anonymousIDs = append(anonymousIDs, request.Header.Get("X-Epismo-Anonymous-Id"))
		_, _ = io.WriteString(w, `{"playbooks":[]}`)
	}))
	defer server.Close()
	configDirectory := t.TempDir()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_CONFIG_DIR", configDirectory)
	t.Setenv("EPISMO_TOKEN", "")

	for range 2 {
		var stdout, stderr bytes.Buffer
		if exit := Main([]string{"playbook", "list"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
			t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
		}
	}
	if len(anonymousIDs) != 2 || anonymousIDs[0] == "" || anonymousIDs[0] != anonymousIDs[1] {
		t.Fatalf("anonymous IDs = %v", anonymousIDs)
	}
	config, err := readConfig()
	if err != nil || config.AnonymousID != anonymousIDs[0] {
		t.Fatalf("config = %#v, err = %v", config, err)
	}
}

func TestEpismoTokenWorksWhenConfigDirectoryIsUnwritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("cannot restrict permissions when running as root")
	}
	parent := t.TempDir()
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o700) })
	configDirectory := filepath.Join(parent, "config")

	var gotAuthorization, gotAnonymousID string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		gotAuthorization = request.Header.Get("Authorization")
		gotAnonymousID = request.Header.Get("X-Epismo-Anonymous-Id")
		_, _ = io.WriteString(w, `{"playbooks":[]}`)
	}))
	defer server.Close()

	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_CONFIG_DIR", configDirectory)
	t.Setenv("EPISMO_TOKEN", "test-token")

	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"playbook", "list"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
	}
	if gotAuthorization != "Bearer test-token" {
		t.Fatalf("authorization = %q", gotAuthorization)
	}
	if !uuidPattern.MatchString(strings.ToLower(gotAnonymousID)) {
		t.Fatalf("anonymous id = %q", gotAnonymousID)
	}
}

func TestPublicPlaybookListFallsBackToAnonymousWithCorruptCredentials(t *testing.T) {
	configDirectory := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDirectory, "credentials"), []byte("{not valid json"), 0o600); err != nil {
		t.Fatalf("write credentials: %v", err)
	}

	var gotAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		gotAuthorization = request.Header.Get("Authorization")
		_, _ = io.WriteString(w, `{"playbooks":[]}`)
	}))
	defer server.Close()

	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_CONFIG_DIR", configDirectory)
	t.Setenv("EPISMO_TOKEN", "")

	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"playbook", "list"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
	}
	if gotAuthorization != "" {
		t.Fatalf("authorization = %q, want anonymous fallback (no auth header)", gotAuthorization)
	}
}

func TestAllPaginationMergesResourceBacklinks(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Get("cursor") == "" {
			_, _ = io.WriteString(w, `{"playbooks":[{"id":"one"}],"resourceBacklinks":[{"playbookId":"one","mentions":[{"stepIndex":0,"resourcePosition":0}]}],"nextCursor":"two"}`)
			return
		}
		_, _ = io.WriteString(w, `{"playbooks":[{"id":"two"}],"resourceBacklinks":[{"playbookId":"two","mentions":[{"stepIndex":1,"resourcePosition":0}]}]}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"playbook", "list", "--all", "--resource-kind", "cli", "--resource-ref", "github:epismoai/cli"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
	}
	if calls != 2 || !strings.Contains(stdout.String(), `"playbookId": "one"`) || !strings.Contains(stdout.String(), `"playbookId": "two"`) {
		t.Fatalf("calls=%d stdout=%s", calls, stdout.String())
	}
}

func TestAllPaginationControlsMayComeFromInput(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Query().Has("all") || r.URL.Query().Has("limit") {
			t.Errorf("client-only pagination controls leaked into query: %s", r.URL.RawQuery)
		}
		if r.URL.Query().Get("pageSize") != "1" {
			t.Errorf("pageSize = %q, want 1", r.URL.Query().Get("pageSize"))
		}
		if r.URL.Query().Get("cursor") == "" {
			_, _ = io.WriteString(w, `{"playbooks":[{"id":"one"}],"nextCursor":"two"}`)
			return
		}
		_, _ = io.WriteString(w, `{"playbooks":[{"id":"two"}],"nextCursor":"three"}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"playbook", "list", "--request", `{"all":true,"limit":2,"pageSize":1}`}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if items, _ := result["playbooks"].([]any); len(items) != 2 {
		t.Fatalf("result = %#v", result)
	}
}

func TestAllPaginationStopsWhenFirstPageReachesLimit(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = io.WriteString(w, `{"playbooks":[{"id":"one"}],"nextCursor":"two"}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"playbook", "list", "--all", "--limit", "1"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestAllPaginationUsesRemainingLimitForLaterPages(t *testing.T) {
	var pageSizes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageSizes = append(pageSizes, r.URL.Query().Get("pageSize"))
		if r.URL.Query().Get("cursor") == "" {
			_, _ = io.WriteString(w, `{"playbooks":[{"id":"one"},{"id":"two"},{"id":"three"}],"nextCursor":"second"}`)
			return
		}
		_, _ = io.WriteString(w, `{"playbooks":[{"id":"four"},{"id":"five"}],"nextCursor":"third"}`)
	}))
	defer server.Close()
	t.Setenv("EPISMO_API_URL", server.URL)
	t.Setenv("EPISMO_TOKEN", "test-token")
	t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	if exit := Main([]string{"playbook", "list", "--all", "--page-size", "3", "--limit", "5"}, "test", strings.NewReader(""), &stdout, &stderr); exit != 0 {
		t.Fatalf("exit = %d stderr=%s", exit, stderr.String())
	}
	if len(pageSizes) != 2 || pageSizes[0] != "3" || pageSizes[1] != "2" {
		t.Fatalf("page sizes = %v", pageSizes)
	}
	var result map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result["playbooks"].([]any)) != 5 || result["nextCursor"] != "third" {
		t.Fatalf("result = %#v", result)
	}
}

func TestCaseStartSeparatesRequestFromInput(t *testing.T) {
	for _, source := range []string{"inline", "file", "stdin", "input-only"} {
		t.Run(source, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != http.MethodPost || r.URL.Path != "/v1/cases" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				input, _ := body["input"].(map[string]any)
				if body["title"] != "Review" || input["customer"] != "Acme" || len(input) != 1 {
					t.Errorf("request and case input were not kept separate: %#v", body)
				}
				for _, field := range []string{"request", "_request"} {
					if _, exists := body[field]; exists {
						t.Errorf("request source leaked into API body: %s", field)
					}
				}
				_, _ = io.WriteString(w, `{"case":{}}`)
			}))
			defer server.Close()
			t.Setenv("EPISMO_API_URL", server.URL)
			t.Setenv("EPISMO_TOKEN", "test-token")
			t.Setenv("EPISMO_CONFIG_DIR", t.TempDir())

			requestJSON := `{"title":"Review","input":{"customer":"Original","obsolete":true}}`
			args := []string{"case", "start"}
			stdin := ""
			switch source {
			case "inline":
				args = append(args, "--request", requestJSON)
			case "file":
				path := filepath.Join(t.TempDir(), "request.json")
				if err := os.WriteFile(path, []byte(requestJSON), 0o600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "--request", "@"+path)
			case "stdin":
				args = append(args, "--request", "-")
				stdin = requestJSON
			case "input-only":
				args = append(args, "--title", "Review")
			}
			args = append(args, "--input", `{"customer":"Acme"}`)
			var stdout, stderr bytes.Buffer
			if exit := Main(args, "test", strings.NewReader(stdin), &stdout, &stderr); exit != 0 {
				t.Fatalf("exit = %d, stderr = %s", exit, stderr.String())
			}
			if calls != 1 {
				t.Fatalf("requests = %d, want 1", calls)
			}
		})
	}
}
