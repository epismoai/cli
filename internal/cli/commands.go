package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
)

func buildCommands() []*command {
	commands := []*command{
		loginCommand(), logoutCommand(), whoamiCommand(), updateCommand(),
		workspaceListCommand(), workspaceCurrentCommand(), workspaceUseCommand(), workspaceClearCommand(), workspaceCreateCommand(), workspaceCheckoutCommand(), workspaceUpdateCommand(), workspaceMemberListCommand(), workspaceMemberUpsertCommand(), workspaceMemberInviteCommand(), workspaceMemberDeleteCommand(), workspaceMemberHandoverCommand(), workspaceInvitationRevokeCommand(),
		teamListCommand(), teamCreateCommand(), teamUpdateCommand(), teamMemberListCommand(), teamMemberAddCommand(), teamMemberUpdateCommand(), teamMemberDeleteCommand(),
		creditBalanceCommand(), creditCheckoutCommand(), tokenCreateCommand(), tokenListCommand(), tokenRevokeCommand(),
	}

	commands = append(commands, sharedTeamCommands()...)
	commands = append(commands, caseCommands()...)
	commands = append(commands, caseSourceCommands()...)
	commands = append(commands, reviewCommands()...)
	memoryPaging := pagingOptions()
	memoryPaging[0].Field = "page_size"
	commands = append(commands,
		apiOperation("memory list", "list Core Memory notes in your active personal or workspace space, or in a team you belong to", nil, http.MethodGet, func(invocation) string {
			return "/v1/memories"
		}, requestQuery, false, append(memoryPaging,
			str("--scope-id", "scope_id", "target scope UUID (personal Space or team ID in the active workspace)"),
			str("--query", "query", "search memory title or content"),
		)...),
		apiOperation("memory create", "create a Core Memory note in an authorized scope", nil, http.MethodPost, func(invocation) string {
			return "/v1/memories"
		}, requestBody, false,
			str("--scope-id", "scope_id", "target scope UUID (personal Space or team ID in the active workspace)"),
			str("--title", "title", "optional short heading (max 160 bytes)"),
			requiredOption(str("--content", "content", "Markdown note body (1 to 4,000 bytes)")),
		),
		apiOperation("memory update", "update a Core Memory note in an authorized scope", []string{"memory-id"}, http.MethodPatch, func(i invocation) string {
			return "/v1/memories/" + escaped(i.positional(0))
		}, requestBody, false,
			str("--scope-id", "scope_id", "target scope UUID (personal Space or team ID in the active workspace)"),
			str("--title", "title", "optional replacement heading (max 160 bytes)"),
			requiredOption(str("--content", "content", "replacement Markdown note body (1 to 4,000 bytes)")),
			integer("--lock-version", "lock_version", "optional expected lock_version for optimistic concurrency"),
		),
		apiOperation("memory delete", "delete a Core Memory note from an authorized scope", []string{"memory-id"}, http.MethodDelete, func(i invocation) string {
			return "/v1/memories/" + escaped(i.positional(0))
		}, requestQuery, false,
			str("--scope-id", "scope_id", "target scope UUID (personal Space or team ID in the active workspace)"),
		),
	)
	findingScope := str("--scope-id", "scope_id", "target scope UUID (personal Space or team ID in the active workspace)")
	findingPaging := pagingOptions()
	findingPaging[0].Field = "page_size"
	commands = append(commands,
		apiOperation("finding list", "list active review findings in an authorized scope", nil, http.MethodGet, func(invocation) string {
			return "/v1/findings"
		}, requestQuery, false, append(findingPaging, findingScope, str("--run-id", "run_id", "filter by originating review run UUID"))...),
		apiOperation("finding graph get", "get the Finding Graph and supporting findings for an authorized scope", nil, http.MethodGet, func(invocation) string {
			return "/v1/findings/graph"
		}, requestQuery, false, findingScope),
		apiOperation("finding delete", "remove a finding from active use", []string{"finding-id"}, http.MethodDelete, func(i invocation) string {
			return "/v1/findings/" + escaped(i.positional(0))
		}, requestQuery, false, findingScope),
	)
	commands = append(commands, caseHandoffCommands()...)
	commands = append(commands, caseTaskCommands()...)
	commands = append(commands, caseRecordCommands()...)
	commands = append(commands, recordCommands()...)
	commands = append(commands, taskCommands()...)
	commands = append(commands, playbookCommands()...)
	commands = append(commands, aliasCommands()...)
	commands = append(commands, playbookSuggestionCommands()...)
	commands = append(commands, suggestionCommands()...)
	commands = append(commands, completionCommand(), doctorCommand(), examplesCommand(), docsCommand())
	return enrichCommands(commands)
}

func enrichCommands(commands []*command) []*command {
	examples := map[string][]string{
		"review team act":        {"epismo -w acme review team act REVIEW_ID --proposal-id PROPOSAL_ID --action create"},
		"review team run":        {"epismo -w acme review team run TEAM_ID"},
		"review team get":        {"epismo -w acme review team get TEAM_ID --job-id JOB_ID", "epismo -w acme review team get TEAM_ID --review-id REVIEW_ID"},
		"review team list":       {"epismo -w acme review team list TEAM_ID --page-size 20"},
		"playbook search":        {"epismo playbook search --query onboarding", "epismo -w acme playbook search onboarding"},
		"playbook create":        {`epismo playbook create --owner me --definition '{"title":"Onboarding","checkpoints":[]}'`, "epismo playbook create --owner me --request @playbook.json"},
		"case start":             {"epismo case start --owner me --title 'Team invitation design'", "epismo case start --owner me --version-id VERSION_ID"},
		"case update":            {`epismo case update CASE_ID --input '{"customer":"Acme"}' --lock-version 1`, `epismo case update CASE_ID --version-id VERSION_ID --input '{"customer":"Acme"}' --lock-version 1`},
		"case list":              {"epismo case list --assigned-to me --status open"},
		"case get":               {"epismo case get CASE_ID"},
		"case source link":       {"epismo case source link CASE_ID --url https://acme.slack.com/archives/C123/p1234567890123456", "epismo case source link CASE_ID --url https://discord.com/channels/123456789012345678/234567890123456789/345678901234567890"},
		"case source unlink":     {"epismo case source unlink CASE_ID SOURCE_ID"},
		"case source refresh":    {"epismo case source refresh CASE_ID SOURCE_ID"},
		"case source get":        {"epismo case source get CASE_ID SOURCE_ID"},
		"review feedback create": {"epismo review feedback create REVIEW_ID --content 'Evidence is missing'"},
		"review feedback list":   {"epismo review feedback list REVIEW_ID"},
		"review feedback delete": {"epismo review feedback delete REVIEW_ID FEEDBACK_UUID"},
		"review case get":        {"epismo review case get CASE_ID", "epismo review case get CASE_ID --review-id REVIEW_ID"},
		"review case list":       {"epismo review case list CASE_ID --page-size 20"},
		"review case run":        {"epismo review case run CASE_ID"},
		"review case act":        {"epismo review case act CASE_ID --review-id REVIEW_ID --proposal-id PROPOSAL_ID --action create"},
		"case review get":        {"epismo case review get CASE_ID", "epismo case review get CASE_ID --review-id REVIEW_ID"},
		"review personal run":    {"epismo review personal run", "epismo -w acme review personal run"},
		"review personal act":    {"epismo review personal act REVIEW_ID --proposal-id PROPOSAL_ID --action create"},
		"case review list":       {"epismo case review list CASE_ID --page-size 20"},
		"case review run":        {"epismo case review run CASE_ID"},
		"case review act":        {"epismo case review act CASE_ID --review-id REVIEW_ID --proposal-id PROPOSAL_ID --action create"},
		"case handoff create":    {"epismo case handoff create SALES_CASE_ID --to-case-id ENGINEERING_CASE_ID", "epismo case handoff create ENGINEERING_CASE_ID --from-case-id SALES_CASE_ID"},
		"case task set status":   {"epismo case task set status TASK_ID --status approved --lock-version LOCK_VERSION"},
		"case record append":     {`epismo case record append CASE_ID --kind note --origin agent --content 'Goal: team invitations. Decision: reuse existing email flow. Open: expiry behavior. Next: inspect invitation code.'`, `epismo case record append CASE_ID --kind note --origin agent --content 'Assessment: shared evidence is sufficient; see the cited results.'`, "epismo case record append CASE_ID --request @record.json"},
		"case record update":     {`epismo case record update RECORD_ID --content 'Updated decision'`},
		"case record delete":     {"epismo case record delete RECORD_ID"},
		"workspace list":         {"epismo workspace list --output table", "epismo --workspace acme workspace member list"},
	}
	for _, command := range commands {
		if values, ok := examples[command.Path]; ok {
			command.Examples = values
		}
		command.Safety.Confirmation = requiresConfirmation(command.Path)
	}
	return commands
}

func requiresConfirmation(path string) bool {
	for _, token := range []string{" disconnect", " unlink", " archive", " delete", " remove", " revoke", " close", " acl", " access set", " set status", "workspace clear"} {
		if strings.Contains(" "+path, token) {
			return true
		}
	}
	return false
}

func completionCommand() *command {
	return &command{Path: "completion", Summary: "print shell completion instructions", Args: []string{"shell"}, Output: outputRaw, Run: func(_ *app, inv invocation) (any, error) {
		shell := inv.positional(0)
		if !contains([]string{"bash", "zsh", "fish", "powershell"}, shell) {
			return nil, &Error{Code: "INVALID_ARGUMENT", Message: "Unsupported shell. Use bash, zsh, fish, or powershell.", ExitCode: 1}
		}
		return completionScript(shell), nil
	}}
}

func completionScript(shell string) string {
	words := []string{}
	for _, command := range buildCommandWords() {
		words = append(words, command)
	}
	joined := strings.Join(words, " ")
	switch shell {
	case "bash":
		return "_epismo() { COMPREPLY=( $(compgen -W '" + joined + "' -- \"${COMP_WORDS[COMP_CWORD]}\") ); }\ncomplete -F _epismo epismo\n"
	case "zsh":
		return "#compdef epismo\n_arguments '*: :((" + strings.Join(words, " ") + "))'\n"
	case "fish":
		return "complete -c epismo -f -a '" + joined + "'\n"
	default:
		return "Register-ArgumentCompleter -Native -CommandName epismo -ScriptBlock { param($wordToComplete) '" + strings.Join(words, "','") + "' | Where-Object { $_ -like \"$wordToComplete*\" } }\n"
	}
}

func buildCommandWords() []string {
	return []string{"login", "logout", "whoami", "workspace", "team", "case", "playbook", "task", "record", "suggestion", "token", "credit", "doctor", "examples", "completion", "docs", "update"}
}

func doctorCommand() *command {
	return &command{Path: "doctor", Summary: "check CLI configuration, authentication, and workspace context", Run: func(a *app, _ invocation) (any, error) {
		config, configErr := readConfig()
		result := map[string]any{"configPath": configPath(), "configReadable": configErr == nil, "apiUrl": a.client.baseURL}
		if config.DefaultWorkspace != nil {
			result["savedWorkspace"] = map[string]any{"id": config.DefaultWorkspace.ID, "handle": config.DefaultWorkspace.Handle}
		}
		ctx, authErr := a.context()
		result["authenticated"] = authErr == nil
		if authErr != nil {
			result["authenticationError"] = errorPayload(normalizeError(authErr))
			return result, nil
		}
		result["workspaceId"] = ctx.WorkspaceID
		return result, nil
	}}
}

func examplesCommand() *command {
	return &command{Path: "examples", Summary: "show common Epismo workflows", Run: func(_ *app, _ invocation) (any, error) {
		return map[string]any{"examples": []any{"epismo login", "epismo case start --owner me --title 'Team invitation design'", "epismo case record append CASE_ID --kind note --origin agent --request @context.json", "epismo case list --assigned-to me --status open", "epismo case get CASE_ID", "epismo playbook list"}}, nil
	}}
}

func docsCommand() *command {
	return &command{Path: "docs", Summary: "show help or documentation for a command"}
}

func loginCommand() *command {
	return &command{Path: "login", Summary: "log in through a browser, or use email with automatic SSO discovery", Input: &inputSpec{}, Safety: commandSafety{DryRun: true}, Options: []optionSpec{str("--email", "email", "use company SSO when configured, otherwise enter a code here")}, Run: func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		return a.login(stringField(payload, "email"))
	}}
}

func logoutCommand() *command {
	return &command{Path: "logout", Summary: "revoke credentials and clear ~/.epismo/credentials", Safety: commandSafety{DryRun: true}, Run: func(a *app, _ invocation) (any, error) { return a.logout() }}
}

func whoamiCommand() *command {
	return &command{Path: "whoami", Summary: "show the currently authenticated user", Run: func(a *app, _ invocation) (any, error) {
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		user, err := a.userInfo(ctx.Auth.AccessToken)
		if err != nil {
			return nil, err
		}
		workspaces, err := a.workspaces(ctx.Auth.AccessToken)
		if err != nil {
			return nil, err
		}
		config := cliConfig{}
		if strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "" {
			config, err = readConfig()
			if err != nil {
				return nil, err
			}
		}
		defaultID := any(nil)
		if config.DefaultWorkspace != nil {
			defaultID = config.DefaultWorkspace.ID
		}
		effective := any(nil)
		if ctx.WorkspaceID != "" {
			effective = ctx.WorkspaceID
		}
		expires := any(nil)
		if ctx.Auth.ExpiresAt != "" {
			expires = ctx.Auth.ExpiresAt
		}
		handle := any(nil)
		if value := stringField(user, "handle"); value != "" {
			handle = value
		}
		accountID := any(nil)
		if value := stringField(user, "account_id"); value != "" {
			accountID = value
		}
		return map[string]any{"auth": map[string]any{"mode": "oauth", "expiresAt": expires}, "user": map[string]any{"id": stringField(user, "sub"), "email": user["email"], "username": user["username"], "handle": handle, "accountId": accountID}, "defaultWorkspaceId": defaultID, "defaultWorkspaceApplied": strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "", "effectiveWorkspaceId": effective, "workspaces": mapsToAny(workspaces)}, nil
	}}
}

func mapsToAny(items []map[string]any) []any {
	result := make([]any, len(items))
	for i := range items {
		result[i] = items[i]
	}
	return result
}

func workspaceListCommand() *command {
	return &command{Path: "workspace list", Summary: "list accessible workspaces", Run: func(a *app, _ invocation) (any, error) {
		auth, err := a.resolveAuthentication()
		if err != nil {
			return nil, err
		}
		items, err := a.workspaces(auth.AccessToken)
		if err != nil {
			return nil, err
		}
		config := cliConfig{}
		if strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "" {
			config, err = readConfig()
			if err != nil {
				return nil, err
			}
		}
		defaultID := ""
		if config.DefaultWorkspace != nil {
			defaultID = config.DefaultWorkspace.ID
		}
		for _, item := range items {
			item["isDefault"] = stringField(item, "id") == defaultID
		}
		return map[string]any{"workspaces": mapsToAny(items)}, nil
	}}
}

func workspaceCurrentCommand() *command {
	return &command{Path: "workspace current", Summary: "show the saved default workspace", Run: func(_ *app, _ invocation) (any, error) {
		config, err := readConfig()
		if err != nil {
			return nil, err
		}
		if config.DefaultWorkspace == nil {
			return map[string]any{"currentWorkspace": nil}, nil
		}
		encoded := map[string]any{"id": config.DefaultWorkspace.ID, "isDefault": true, "source": "local_config"}
		if config.DefaultWorkspace.Handle != "" {
			encoded["handle"] = config.DefaultWorkspace.Handle
		}
		if config.DefaultWorkspace.AccountID != "" {
			encoded["accountId"] = config.DefaultWorkspace.AccountID
		}
		if config.DefaultWorkspace.Role != "" {
			encoded["role"] = config.DefaultWorkspace.Role
		}
		return map[string]any{"currentWorkspace": encoded}, nil
	}}
}

func workspaceUseCommand() *command {
	return &command{Path: "workspace use", Summary: "set the default workspace by ID or handle", Args: []string{"workspace"}, Examples: []string{"epismo workspace use acme", "epismo workspace use ws_01abc"}, Safety: commandSafety{DryRun: true}, Run: func(a *app, inv invocation) (any, error) {
		auth, err := a.resolveAuthentication()
		if err != nil {
			return nil, err
		}
		items, err := a.workspaces(auth.AccessToken)
		if err != nil {
			return nil, err
		}
		requested := strings.TrimSpace(inv.positional(0))
		var matched map[string]any
		for _, item := range items {
			if stringField(item, "id") == requested || strings.EqualFold(stringField(item, "handle"), requested) {
				matched = item
				break
			}
		}
		if matched == nil {
			return nil, &Error{Code: "WORKSPACE_NOT_FOUND", Message: "Workspace not found or not accessible: " + requested, Hint: "Run `epismo workspace list` to see accessible workspaces.", ExitCode: 1}
		}
		config, err := readConfig()
		if err != nil {
			return nil, err
		}
		config.DefaultWorkspace = workspaceFromMap(matched)
		if err := writeConfig(config); err != nil {
			return nil, err
		}
		matched["isDefault"] = true
		return map[string]any{"workspace": matched}, nil
	}}
}

func workspaceClearCommand() *command {
	return &command{Path: "workspace clear", Summary: "clear the saved workspace (reverts to personal space)", Safety: commandSafety{DryRun: true}, Run: func(_ *app, _ invocation) (any, error) {
		config, err := readConfig()
		if err != nil {
			return nil, err
		}
		previous := any(nil)
		if config.DefaultWorkspace != nil {
			previousWorkspace := map[string]any{"id": config.DefaultWorkspace.ID}
			if config.DefaultWorkspace.Handle != "" {
				previousWorkspace["handle"] = config.DefaultWorkspace.Handle
			}
			if config.DefaultWorkspace.AccountID != "" {
				previousWorkspace["accountId"] = config.DefaultWorkspace.AccountID
			}
			if config.DefaultWorkspace.Role != "" {
				previousWorkspace["role"] = config.DefaultWorkspace.Role
			}
			previous = previousWorkspace
		}
		config.DefaultWorkspace = nil
		if err := writeConfig(config); err != nil {
			return nil, err
		}
		return map[string]any{"cleared": true, "previousWorkspace": previous}, nil
	}}
}

func workspaceCreateCommand() *command {
	cmd := apiOperationUnscoped("workspace create", "create a new workspace", nil, http.MethodPost, staticEndpoint("/v1/workspaces"), requestBody, false, str("--handle", "handle", "workspace handle (URL-safe slug)"), str("--team-invitation-token", "teamInvitationToken", "accept a team invitation atomically with workspace creation"))
	oldRun := cmd.Run
	cmd.Run = func(a *app, inv invocation) (any, error) {
		created, err := oldRun(a, inv)
		if err != nil {
			return nil, err
		}
		object := created.(map[string]any)
		workspace, _ := object["workspace"].(map[string]any)
		id := stringField(workspace, "id")
		if id == "" {
			return object, nil
		}
		ctx, contextErr := a.context()
		if contextErr != nil {
			normalized := normalizeError(contextErr)
			checkoutError := errorPayload(normalized)
			checkoutError["hint"] = fmt.Sprintf("Retry with `epismo workspace checkout %s`.", id)
			object["checkoutError"] = checkoutError
			return object, nil
		}
		checkout, checkoutErr := a.client.request(http.MethodPost, "/v1/workspaces/"+escaped(id)+"/checkout", ctx.Auth.AccessToken, nil)
		if checkoutErr != nil {
			normalized := normalizeError(checkoutErr)
			checkoutError := errorPayload(normalized)
			checkoutError["hint"] = fmt.Sprintf("Retry with `epismo workspace checkout %s`.", id)
			object["checkoutError"] = checkoutError
			return object, nil
		}
		for key, value := range checkout {
			object[key] = value
		}
		return object, nil
	}
	return cmd
}

func workspaceCheckoutCommand() *command {
	return apiOperationUnscoped("workspace checkout", "start or resume a workspace subscription", []string{"workspace-id"}, http.MethodPost, func(i invocation) string { return "/v1/workspaces/" + escaped(i.positional(0)) + "/checkout" }, requestNone, false)
}
func workspaceUpdateCommand() *command {
	return apiOperationUnscoped("workspace update", "update a workspace you own", []string{"workspace-id"}, http.MethodPatch, func(i invocation) string { return "/v1/workspaces/" + escaped(i.positional(0)) }, requestBody, false, str("--handle", "handle", "updated workspace handle"))
}

func workspaceIDOption() optionSpec {
	return str("--workspace-id", "workspaceId", "workspace ID (use --workspace for an ID or handle)")
}

func workspaceMemberHandoverCommand() *command {
	return apiOperationUnscoped("workspace member handover", "preview or execute responsibility and access handover before removing a member; defaults to preview", []string{"workspace-id"}, http.MethodPost, func(i invocation) string { return "/v1/workspaces/" + escaped(i.positional(0)) + "/member-handover" }, requestBody, true,
		requiredOption(str("--member-id", "memberId", "departing member's user ID")),
		requiredOption(str("--successor-id", "successorId", "successor member's user ID")),
		defaultOption(boolOption("--preview", "preview", "preview only; pass --preview=false to execute"), true),
		boolOption("--transfer-approvals", "transferApprovals", "also transfer open approval tasks"),
		boolOption("--finalize", "finalize", "final cleanup after membership has already been removed; does not remove the member"))
}

func workspaceMemberListCommand() *command {
	return &command{Path: "workspace member list", Summary: "list members in a workspace", Options: []optionSpec{workspaceIDOption()}, Run: func(a *app, inv invocation) (any, error) {
		return selectedWorkspaceRequest(a, inv.text("workspaceId"), http.MethodGet, "/members", nil)
	}}
}

func selectedWorkspaceRequest(a *app, workspaceID, method, suffix string, body any) (map[string]any, error) {
	ctx, err := a.context()
	if err != nil {
		return nil, err
	}
	if workspaceID == "" {
		workspaceID = ctx.WorkspaceID
	}
	if workspaceID == "" {
		return nil, &Error{Code: "INVALID_INPUT", Message: "No workspace selected.", Hint: "Run `epismo workspace use <workspace-id>` first, or pass --workspace-id.", ExitCode: 1}
	}
	return a.client.request(method, "/v1/workspaces/"+escaped(workspaceID)+suffix, ctx.Auth.AccessToken, body)
}

func workspaceMemberUpsertCommand() *command {
	return &command{Path: "workspace member upsert", Summary: "add a workspace member or update the member role", Args: []string{"user-ids"}, Options: []optionSpec{workspaceIDOption(), requiredOption(choice("--role", "role", "owner | admin | member", "owner", "admin", "member"))}, Safety: commandSafety{DryRun: true}, Run: func(a *app, inv invocation) (any, error) {
		users, err := stringArray(inv.positional(0), "<user-ids>")
		if err != nil {
			return nil, err
		}
		return selectedWorkspaceRequest(a, inv.text("workspaceId"), http.MethodPut, "/members", map[string]any{"userIds": users, "role": inv.text("role")})
	}}
}
func workspaceMemberInviteCommand() *command {
	return &command{Path: "workspace member invite", Summary: "invite email addresses to a workspace", Args: []string{"emails"}, Options: []optionSpec{workspaceIDOption()}, Safety: commandSafety{DryRun: true}, Run: func(a *app, inv invocation) (any, error) {
		emails, err := stringArray(inv.positional(0), "<emails>")
		if err != nil {
			return nil, err
		}
		return selectedWorkspaceRequest(a, inv.text("workspaceId"), http.MethodPut, "/members", map[string]any{"emails": emails})
	}}
}
func workspaceMemberDeleteCommand() *command {
	return &command{Path: "workspace member delete", Summary: "remove a workspace member", Args: []string{"user-ids"}, Options: []optionSpec{workspaceIDOption()}, Safety: commandSafety{DryRun: true}, Run: func(a *app, inv invocation) (any, error) {
		users, err := stringArray(inv.positional(0), "<user-ids>")
		if err != nil {
			return nil, err
		}
		return selectedWorkspaceRequest(a, inv.text("workspaceId"), http.MethodDelete, "/members?userIds="+url.QueryEscape(strings.Join(users, ",")), nil)
	}}
}
func workspaceInvitationRevokeCommand() *command {
	return &command{Path: "workspace invitation revoke", Summary: "revoke a pending workspace invitation", Args: []string{"invitation-id"}, Options: []optionSpec{workspaceIDOption()}, Safety: commandSafety{DryRun: true}, Run: func(a *app, inv invocation) (any, error) {
		return selectedWorkspaceRequest(a, inv.text("workspaceId"), http.MethodDelete, "/invitations/"+escaped(inv.positional(0)), nil)
	}}
}

func teamListCommand() *command {
	return apiOperation("team list", "list teams visible in the selected workspace", nil, http.MethodGet, staticEndpoint("/v1/teams"), requestNone, false)
}
func teamCreateCommand() *command {
	return apiOperation("team create", "create a team in the selected workspace", nil, http.MethodPost, staticEndpoint("/v1/teams"), requestBody, false, str("--name", "name", "team name"), str("--description", "description", "team description"), boolOption("--universal", "universal", "automatically include all current and future workspace members (owner/admin only)"))
}
func teamUpdateCommand() *command {
	return apiOperation("team update", "update a team you can access", []string{"team-id"}, http.MethodPatch, func(i invocation) string { return "/v1/teams/" + escaped(i.positional(0)) }, requestBody, false, str("--name", "name", "updated team name"), str("--description", "description", "updated team description"), boolOption("--universal", "universal", "automatically include all current and future workspace members (owner/admin only)"))
}

func teamMemberListCommand() *command {
	cmd := apiOperation("team member list", "list members across one or more teams", nil, http.MethodPost, staticEndpoint("/v1/teams/members/list"), requestBody, false, csv("--team-ids", "teamIds", "JSON array or comma-separated team ids"))
	cmd.Safety.DryRun = false // This POST is a read-only batch lookup.
	old := cmd.Run
	cmd.Run = func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		ids, err := stringArray(payload["teamIds"], "teamIds")
		if err != nil || len(ids) == 0 {
			return nil, &Error{Code: "INVALID_INPUT", Message: `"teamIds" is required.`, Hint: "Pass --team-ids <id1,id2>.", ExitCode: 1}
		}
		_ = old
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		return a.client.request(http.MethodPost, withWorkspace("/v1/teams/members/list", ctx.WorkspaceID), ctx.Auth.AccessToken, map[string]any{"teamIds": ids})
	}
	return cmd
}

func teamMemberAddCommand() *command    { return teamMemberMutation("add", http.MethodPut) }
func teamMemberDeleteCommand() *command { return teamMemberMutation("delete", http.MethodDelete) }
func teamMemberUpdateCommand() *command {
	return &command{
		Path:    "team member update",
		Summary: "update a team member's responsibility",
		Args:    []string{"user-id"},
		Options: []optionSpec{
			requiredOption(str("--team-id", "teamId", "team id")),
			requiredOption(str("--responsibility", "responsibility", "member responsibility within the team (pass empty string to clear)")),
			workspaceIDOption(),
		},
		Safety: commandSafety{DryRun: true},
		Run: func(a *app, inv invocation) (any, error) {
			ctx, err := a.context()
			if err != nil {
				return nil, err
			}
			workspaceID := strings.TrimSpace(inv.text("workspaceId"))
			if workspaceID == "" {
				workspaceID = ctx.WorkspaceID
			}
			if workspaceID == "" && strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "" {
				return nil, &Error{Code: "INVALID_INPUT", Message: "No workspace selected.", Hint: "Run `epismo workspace use <workspace-id>` first, or pass --workspace-id.", ExitCode: 1}
			}
			userID := strings.TrimSpace(inv.positional(0))
			if userID == "" {
				return nil, &Error{Code: "INVALID_INPUT", Message: "<user-id> is required.", ExitCode: 1}
			}
			path := "/v1/teams/" + escaped(inv.text("teamId")) + "/members/" + escaped(userID)
			body := map[string]any{"responsibility": inv.text("responsibility")}
			return a.client.request(http.MethodPatch, withWorkspace(path, workspaceID), ctx.Auth.AccessToken, body)
		},
	}
}
func teamMemberMutation(name, method string) *command {
	return &command{Path: "team member " + name, Summary: name + " member(s) in a team", Args: []string{"user-ids"}, Options: []optionSpec{requiredOption(str("--team-id", "teamId", "team id")), workspaceIDOption()}, Safety: commandSafety{DryRun: true}, Run: func(a *app, inv invocation) (any, error) {
		users, err := stringArray(inv.positional(0), "<user-ids>")
		if err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		workspaceID := strings.TrimSpace(inv.text("workspaceId"))
		if workspaceID == "" {
			workspaceID = ctx.WorkspaceID
		}
		if workspaceID == "" && strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "" {
			return nil, &Error{Code: "INVALID_INPUT", Message: "No workspace selected.", Hint: "Run `epismo workspace use <workspace-id>` first, or pass --workspace-id.", ExitCode: 1}
		}
		path := "/v1/teams/" + escaped(inv.text("teamId")) + "/members"
		var body any
		if method == http.MethodPut {
			body = map[string]any{"userIds": users}
		} else {
			path += "?userIds=" + url.QueryEscape(strings.Join(users, ","))
		}
		return a.client.request(method, withWorkspace(path, workspaceID), ctx.Auth.AccessToken, body)
	}}
}

func creditBalanceCommand() *command {
	return apiOperation("credit balance", "show current credit balance", nil, http.MethodGet, staticEndpoint("/v1/credits"), requestNone, false)
}
func creditCheckoutCommand() *command {
	cmd := apiOperation("credit checkout", "start a credit purchase and get a checkout URL", nil, http.MethodPost, staticEndpoint("/v1/credits"), requestBody, false, integer("--quantity", "quantity", "Number of credits to add"))
	cmd.Run = func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		quantity, ok := exactInteger(payload["quantity"])
		if !ok || quantity <= 0 {
			return nil, &Error{Code: "INVALID_INPUT", Message: `"quantity" is required and must be a positive integer.`, Hint: "Pass --quantity 500 or use --request @file.json.", ExitCode: 1}
		}
		if quantity < 500 {
			return nil, &Error{Code: "INVALID_INPUT", Message: "Minimum total purchase is 500 credits.", ExitCode: 1}
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		return a.client.request(http.MethodPost, withWorkspace("/v1/credits", ctx.WorkspaceID), ctx.Auth.AccessToken, map[string]any{"quantity": quantity})
	}
	return cmd
}
func tokenCreateCommand() *command {
	cmd := apiOperation("token create", "issue a workspace-scoped CLI token for CI/CD pipelines", nil, http.MethodPost, staticEndpoint("/v1/cli/tokens"), requestBody, false, str("--workspace-id", "workspaceId", "workspace to scope the token to"))
	cmd.Run = func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		workspaceID := strings.TrimSpace(stringField(payload, "workspaceId"))
		if workspaceID == "" {
			workspaceID = ctx.WorkspaceID
		}
		body := map[string]any{}
		if workspaceID != "" {
			body["workspaceId"] = workspaceID
		}
		return a.client.request(http.MethodPost, "/v1/cli/tokens", ctx.Auth.AccessToken, body)
	}
	return cmd
}

func tokenListCommand() *command {
	cmd := apiOperationUnscoped("token list", "list your issued CLI tokens", nil, http.MethodGet, staticEndpoint("/v1/cli/tokens"), requestQuery, false, str("--workspace-id", "workspaceId", "workspace the tokens were scoped to"))
	cmd.Run = func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		workspaceID := strings.TrimSpace(stringField(payload, "workspaceId"))
		if workspaceID == "" {
			workspaceID = ctx.WorkspaceID
		}
		return a.client.request(http.MethodGet, withWorkspace("/v1/cli/tokens", workspaceID), ctx.Auth.AccessToken, nil)
	}
	return cmd
}

func tokenRevokeCommand() *command {
	cmd := apiOperationUnscoped("token revoke", "revoke a CLI token by ID", []string{"token-id"}, http.MethodDelete, func(i invocation) string { return "/v1/cli/tokens/" + escaped(i.positional(0)) }, requestQuery, false, str("--workspace-id", "workspaceId", "workspace the token was scoped to"))
	cmd.Run = func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		workspaceID := strings.TrimSpace(stringField(payload, "workspaceId"))
		if workspaceID == "" {
			workspaceID = ctx.WorkspaceID
		}
		return a.client.request(http.MethodDelete, withWorkspace("/v1/cli/tokens/"+escaped(inv.positional(0)), workspaceID), ctx.Auth.AccessToken, nil)
	}
	return cmd
}
