package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type commandOperation struct {
	method string
	path   string
}

func TestOpenAPIContractMetadata(t *testing.T) {
	contract := readOpenAPIContract(t)
	if version := stringField(contract, "openapi"); version != "3.1.0" {
		t.Fatalf("OpenAPI version = %q, want 3.1.0", version)
	}
	info, _ := contract["info"].(map[string]any)
	if version := stringField(info, "version"); version == "" {
		t.Fatal("OpenAPI info.version is missing")
	}

	paths, _ := contract["paths"].(map[string]any)
	for _, rawPath := range paths {
		path, _ := rawPath.(map[string]any)
		for _, rawOperation := range path {
			operation, _ := rawOperation.(map[string]any)
			responses, _ := operation["responses"].(map[string]any)
			if _, ok := responses["402"]; ok {
				return
			}
		}
	}
	t.Fatal("OpenAPI contract does not document HTTP 402")
}

func TestEveryRemoteCommandUsesDocumentedOperation(t *testing.T) {
	contract := readOpenAPIContract(t)
	operations := map[string]commandOperation{
		"case transfer":                   {"post", "/v1/cases/{caseId}/transfer"},
		"playbook transfer":               {"post", "/v1/playbooks/{playbookId}/transfer"},
		"memory list":                     {"get", "/v1/memories"},
		"memory create":                   {"post", "/v1/memories"},
		"memory update":                   {"patch", "/v1/memories/{memoryId}"},
		"memory delete":                   {"delete", "/v1/memories/{memoryId}"},
		"finding list":                    {"get", "/v1/findings"},
		"finding graph get":               {"get", "/v1/findings/graph"},
		"finding delete":                  {"delete", "/v1/findings/{findingId}"},
		"workspace list":                  {"get", "/v1/workspaces"},
		"workspace use":                   {"get", "/v1/workspaces"},
		"workspace create":                {"post", "/v1/workspaces"},
		"workspace checkout":              {"post", "/v1/workspaces/{workspaceId}/checkout"},
		"workspace update":                {"patch", "/v1/workspaces/{workspaceId}"},
		"workspace member list":           {"get", "/v1/workspaces/{workspaceId}/members"},
		"workspace member upsert":         {"put", "/v1/workspaces/{workspaceId}/members"},
		"workspace member invite":         {"put", "/v1/workspaces/{workspaceId}/members"},
		"workspace member delete":         {"delete", "/v1/workspaces/{workspaceId}/members"},
		"workspace invitation revoke":     {"delete", "/v1/workspaces/{workspaceId}/invitations/{invitationId}"},
		"team invite":                     {"post", "/v1/teams/{teamId}/invitations"},
		"team invitation list":            {"get", "/v1/teams/{teamId}/invitations"},
		"team invitation revoke":          {"delete", "/v1/teams/{teamId}/invitations/{invitationId}"},
		"team invitation get":             {"get", "/v1/invitations/{token}"},
		"team invitation accept":          {"post", "/v1/invitations/{token}/accept"},
		"team disconnect":                 {"delete", "/v1/teams/{teamId}/connection"},
		"playbook copy":                   {"post", "/v1/playbooks/{id}/copies"},
		"playbook copies list":            {"get", "/v1/playbooks/{id}/copies"},
		"team list":                       {"get", "/v1/teams"},
		"team create":                     {"post", "/v1/teams"},
		"team update":                     {"patch", "/v1/teams/{teamId}"},
		"team member list":                {"post", "/v1/teams/members/list"},
		"team member add":                 {"put", "/v1/teams/{teamId}/members"},
		"team member update":              {"patch", "/v1/teams/{teamId}/members/{userId}"},
		"team member delete":              {"delete", "/v1/teams/{teamId}/members"},
		"credit balance":                  {"get", "/v1/credits"},
		"credit checkout":                 {"post", "/v1/credits"},
		"token create":                    {"post", "/v1/cli/tokens"},
		"token list":                      {"get", "/v1/cli/tokens"},
		"token revoke":                    {"delete", "/v1/cli/tokens/{tokenId}"},
		"playbook search":                 {"get", "/v1/playbooks"},
		"playbook list":                   {"get", "/v1/playbooks"},
		"playbook resource list":          {"get", "/v1/playbook-resources"},
		"playbook create":                 {"post", "/v1/playbooks"},
		"playbook get":                    {"get", "/v1/playbooks/{playbookId}"},
		"playbook version list":           {"get", "/v1/playbooks/{playbookId}/versions"},
		"playbook version get":            {"get", "/v1/playbooks/{playbookId}/versions/{versionId}"},
		"playbook version archive":        {"delete", "/v1/playbooks/{playbookId}/versions/{versionId}"},
		"playbook version publish":        {"post", "/v1/playbooks/{playbookId}/versions"},
		"playbook draft get":              {"get", "/v1/playbooks/{playbookId}/draft"},
		"playbook draft save":             {"put", "/v1/playbooks/{playbookId}/draft"},
		"playbook draft discard":          {"delete", "/v1/playbooks/{playbookId}/draft"},
		"playbook draft publish":          {"post", "/v1/playbooks/{playbookId}/draft/publish"},
		"playbook access get":             {"get", "/v1/playbooks/{playbookId}/access"},
		"playbook access set":             {"put", "/v1/playbooks/{playbookId}/access"},
		"playbook archive":                {"delete", "/v1/playbooks/{playbookId}"},
		"playbook share":                  {"post", "/v1/playbooks/{playbookId}/share"},
		"playbook alias set":              {"put", "/v1/aliases"},
		"playbook alias list":             {"get", "/v1/aliases"},
		"playbook alias delete":           {"delete", "/v1/aliases/{alias}"},
		"case start":                      {"post", "/v1/cases"},
		"case get":                        {"get", "/v1/cases/{caseId}"},
		"review feedback create":          {"post", "/v1/reviews/{runId}/feedback"},
		"review feedback list":            {"get", "/v1/reviews/{runId}/feedback"},
		"review feedback delete":          {"delete", "/v1/reviews/{runId}/feedback/{feedbackId}"},
		"review delete":                   {"delete", "/v1/reviews/{runId}"},
		"review cancel":                   {"post", "/v1/reviews/jobs/{jobId}/cancel"},
		"review team act":                 {"post", "/v1/reviews/{runId}/actions"},
		"review team get":                 {"get", "/v1/teams/{teamId}/reviews"},
		"review team list":                {"get", "/v1/teams/{teamId}/reviews/history"},
		"review team run":                 {"post", "/v1/teams/{teamId}/reviews"},
		"review team schedule get":        {"get", "/v1/teams/{teamId}/reviews/schedule"},
		"review team schedule set":        {"put", "/v1/teams/{teamId}/reviews/schedule"},
		"review team schedule delete":     {"delete", "/v1/teams/{teamId}/reviews/schedule"},
		"review team watch get":           {"get", "/v1/teams/{teamId}/reviews/watch"},
		"review team watch set":           {"put", "/v1/teams/{teamId}/reviews/watch"},
		"review personal get":             {"get", "/v1/me/reviews"},
		"review personal list":            {"get", "/v1/me/reviews/history"},
		"review personal act":             {"post", "/v1/reviews/{runId}/actions"},
		"review personal run":             {"post", "/v1/me/reviews"},
		"review personal schedule get":    {"get", "/v1/me/reviews/schedule"},
		"review personal schedule set":    {"put", "/v1/me/reviews/schedule"},
		"review personal schedule delete": {"delete", "/v1/me/reviews/schedule"},
		"review personal watch get":       {"get", "/v1/me/reviews/watch"},
		"review personal watch set":       {"put", "/v1/me/reviews/watch"},
		"review case get":                 {"get", "/v1/cases/{caseId}/reviews"},
		"review case list":                {"get", "/v1/cases/{caseId}/reviews/history"},
		"review case run":                 {"post", "/v1/cases/{caseId}/reviews"},
		"review case act":                 {"post", "/v1/cases/{caseId}/reviews/actions"},
		"case review get":                 {"get", "/v1/cases/{caseId}/reviews"},
		"case review list":                {"get", "/v1/cases/{caseId}/reviews/history"},
		"case review run":                 {"post", "/v1/cases/{caseId}/reviews"},
		"case review act":                 {"post", "/v1/cases/{caseId}/reviews/actions"},
		"case list":                       {"get", "/v1/cases"},
		"case access get":                 {"get", "/v1/cases/{caseId}/access"},
		"case access set":                 {"put", "/v1/cases/{caseId}/access"},
		"case share":                      {"post", "/v1/cases/{caseId}/share"},
		"case assign":                     {"patch", "/v1/cases/{caseId}/assignee"},
		"case update":                     {"patch", "/v1/cases/{caseId}"},
		"case handoff create":             {"post", "/v1/cases/{caseId}/handoffs"},
		"case handoff":                    {"post", "/v1/cases/{caseId}/handoffs"},
		"case handoff remove":             {"delete", "/v1/cases/{caseId}/handoffs/{handoffId}"},
		"case handoff delete":             {"delete", "/v1/cases/{caseId}/handoffs/{handoffId}"},
		"case handoff graph get":          {"get", "/v1/cases/{caseId}/handoff-graph"},
		"case handoff graph":              {"get", "/v1/cases/{caseId}/handoff-graph"},
		"case handoff candidates list":    {"get", "/v1/cases/{caseId}/handoff-candidates"},
		"case handoff candidate list":     {"get", "/v1/cases/{caseId}/handoff-candidates"},
		"case close":                      {"post", "/v1/cases/{caseId}/close"},
		"case reopen":                     {"post", "/v1/cases/{caseId}/reopen"},
		"case task create":                {"post", "/v1/cases/{caseId}/tasks"},
		"case task list":                  {"get", "/v1/cases/{caseId}/tasks"},
		"case task get":                   {"get", "/v1/tasks/{taskId}"},
		"case task update":                {"patch", "/v1/tasks/{taskId}"},
		"case task set status":            {"post", "/v1/tasks/{taskId}/status"},
		"case source link":                {"post", "/v1/cases/{caseId}/sources"},
		"case source unlink":              {"delete", "/v1/cases/{caseId}/sources/{sourceId}"},
		"case source refresh":             {"post", "/v1/cases/{caseId}/sources/{sourceId}/refresh"},
		"case source get":                 {"get", "/v1/cases/{caseId}/sources/{sourceId}"},
		"case record append":              {"post", "/v1/cases/{caseId}/records"},
		"case record list":                {"get", "/v1/cases/{caseId}/records"},
		"case record update":              {"patch", "/v1/records/{recordId}"},
		"case record delete":              {"delete", "/v1/records/{recordId}"},
		"record append":                   {"post", "/v1/cases/{caseId}/records"},
		"record list":                     {"get", "/v1/cases/{caseId}/records"},
		"record update":                   {"patch", "/v1/records/{recordId}"},
		"record delete":                   {"delete", "/v1/records/{recordId}"},
		"task create":                     {"post", "/v1/cases/{caseId}/tasks"},
		"task list":                       {"get", "/v1/tasks"},
		"task get":                        {"get", "/v1/tasks/{taskId}"},
		"task update":                     {"patch", "/v1/tasks/{taskId}"},
		"task set status":                 {"post", "/v1/tasks/{taskId}/status"},
		"playbook suggestion create":      {"post", "/v1/playbooks/{playbookId}/suggestions"},
		"playbook suggestion get":         {"get", "/v1/suggestions/{suggestionId}"},
		"playbook suggestion list":        {"get", "/v1/playbooks/{playbookId}/suggestions"},
		"playbook suggestion update":      {"patch", "/v1/suggestions/{suggestionId}"},
		"playbook suggestion resolve":     {"post", "/v1/suggestions/{suggestionId}/resolve"},
		"suggestion create":               {"post", "/v1/playbooks/{playbookId}/suggestions"},
		"suggestion get":                  {"get", "/v1/suggestions/{suggestionId}"},
		"suggestion list":                 {"get", "/v1/suggestions"},
		"suggestion update":               {"patch", "/v1/suggestions/{suggestionId}"},
		"suggestion resolve":              {"post", "/v1/suggestions/{suggestionId}/resolve"},
	}
	operations["workspace member handover"] = commandOperation{"post", "/v1/workspaces/{workspaceId}/member-handover"}
	operations["playbook restore"] = commandOperation{"post", "/v1/playbooks/{playbookId}/restore"}
	operations["case archive"] = commandOperation{"post", "/v1/cases/{caseId}/archive"}
	operations["case restore"] = commandOperation{"post", "/v1/cases/{caseId}/restore"}
	operations["case delete"] = commandOperation{"delete", "/v1/cases/{caseId}"}
	operations["playbook assign"] = commandOperation{"patch", "/v1/playbooks/{playbookId}/assignee"}
	localOrAuth := map[string]bool{
		"login": true, "logout": true, "whoami": true, "update": true, "completion": true, "doctor": true, "examples": true, "docs": true,
		"workspace current": true, "workspace clear": true,
	}
	for _, cmd := range buildCommands() {
		operation, remote := operations[cmd.Path]
		if !remote {
			if !localOrAuth[cmd.Path] {
				t.Errorf("command %q has no API contract mapping", cmd.Path)
			}
			continue
		}
		if contractOperation(contract, operation.path, operation.method) == nil {
			t.Errorf("command %q uses undocumented operation %s %s", cmd.Path, strings.ToUpper(operation.method), operation.path)
		}
		delete(operations, cmd.Path)
	}
	if len(operations) > 0 {
		missing := make([]string, 0, len(operations))
		for path := range operations {
			missing = append(missing, path)
		}
		sort.Strings(missing)
		t.Errorf("contract mappings have no command: %v", missing)
	}

	for _, operation := range []commandOperation{
		{"post", "/v1/login-options"},
		{"post", "/v1/otp-tokens"},
		{"post", "/oauth/token"},
		{"get", "/oauth/userinfo"},
		{"get", "/v1/workspaces"},
		{"post", "/oauth/revoke"},
		{"get", "/v1/aliases/resolve"},
	} {
		if contractOperation(contract, operation.path, operation.method) == nil {
			t.Errorf("authentication/helper operation is undocumented: %s %s", strings.ToUpper(operation.method), operation.path)
		}
	}
}

func TestQueryCommandOptionsMatchOpenAPI(t *testing.T) {
	contract := readOpenAPIContract(t)
	routes := map[string]string{
		"finding list":                 "/v1/findings",
		"finding graph get":            "/v1/findings/graph",
		"review personal get":          "/v1/me/reviews",
		"review personal list":         "/v1/me/reviews/history",
		"review case get":              "/v1/cases/{caseId}/reviews",
		"review case list":             "/v1/cases/{caseId}/reviews/history",
		"case review get":              "/v1/cases/{caseId}/reviews",
		"case review list":             "/v1/cases/{caseId}/reviews/history",
		"playbook copies list":         "/v1/playbooks/{id}/copies",
		"playbook search":              "/v1/playbooks",
		"playbook list":                "/v1/playbooks",
		"playbook resource list":       "/v1/playbook-resources",
		"playbook version list":        "/v1/playbooks/{playbookId}/versions",
		"playbook alias list":          "/v1/aliases",
		"case list":                    "/v1/cases",
		"case handoff graph get":       "/v1/cases/{caseId}/handoff-graph",
		"case handoff candidates list": "/v1/cases/{caseId}/handoff-candidates",
		"case task list":               "/v1/cases/{caseId}/tasks",
		"case record list":             "/v1/cases/{caseId}/records",
		"task list":                    "/v1/tasks",
		"playbook suggestion list":     "/v1/playbooks/{playbookId}/suggestions",
		"suggestion list":              "/v1/suggestions",
		"token list":                   "/v1/cli/tokens",
	}
	commands := map[string]*command{}
	for _, cmd := range buildCommands() {
		commands[cmd.Path] = cmd
	}
	for commandPath, route := range routes {
		t.Run(commandPath, func(t *testing.T) {
			operation := contractOperation(contract, route, "get")
			if operation == nil {
				t.Fatalf("GET %s is missing", route)
			}
			documented := map[string]bool{}
			if parameters, ok := operation["parameters"].([]any); ok {
				for _, raw := range parameters {
					parameter, _ := raw.(map[string]any)
					if parameter["in"] == "query" {
						documented[stringField(parameter, "name")] = true
					}
				}
			}
			for _, option := range commands[commandPath].Options {
				if strings.HasPrefix(option.Field, "_") {
					continue
				}
				if !documented[option.Field] {
					t.Errorf("option %s (%s) is absent from GET %s query parameters", option.Name, option.Field, route)
				}
			}
		})
	}
}

func readOpenAPIContract(t *testing.T) map[string]any {
	t.Helper()
	path := os.Getenv("EPISMO_OPENAPI_CONTRACT")
	if path == "" {
		path = filepath.Join("..", "..", "contracts", "openapi.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var contract map[string]any
	if err := json.Unmarshal(data, &contract); err != nil {
		t.Fatal(err)
	}
	return contract
}

func contractOperation(contract map[string]any, path, method string) map[string]any {
	paths, _ := contract["paths"].(map[string]any)
	pathItem, _ := paths[path].(map[string]any)
	operation, _ := pathItem[method].(map[string]any)
	return operation
}
