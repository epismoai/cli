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
	commands = append(commands, accessInvitationCommands()...)
	commands = append(commands, caseCommands()...)
	commands = append(commands, caseSourceCommands()...)
	commands = append(commands, reviewCommands()...)
	commands = append(commands, fileCommands()...)
	memorySpace := str("--space-id", "spaceId", "target Space UUID or \"me\" (default: \"me\")")
	commands = append(commands,
		apiOperation("memory list", "list Core Memory notes in your active personal Space, or in a team Space you belong to", nil, http.MethodGet, func(invocation) string {
			return "/v1/memories"
		}, requestQuery, false, append(pagingOptions(),
			memorySpace,
			str("--query", "query", "search memory title or content"),
		)...),
		apiOperation("memory create", "create a Core Memory note in an authorized Space", nil, http.MethodPost, func(invocation) string {
			return "/v1/memories"
		}, requestBody, false,
			memorySpace,
			str("--title", "title", "optional short heading (max 160 characters)"),
			requiredOption(str("--content", "content", "Markdown note body (1 to 4,000 characters)")),
		),
		apiOperation("memory update", "update a Core Memory note in an authorized Space", []string{"memory-id"}, http.MethodPatch, func(i invocation) string {
			return "/v1/memories/" + escaped(i.positional(0))
		}, requestBody, false,
			memorySpace,
			str("--title", "title", "optional replacement heading (max 160 characters)"),
			requiredOption(str("--content", "content", "replacement Markdown note body (1 to 4,000 characters)")),
			integer("--lock-version", "lockVersion", "optional expected lockVersion for optimistic concurrency; required to restore a deleted note"),
		),
		apiOperation("memory delete", "delete a Core Memory note from an authorized Space", []string{"memory-id"}, http.MethodDelete, func(i invocation) string {
			return "/v1/memories/" + escaped(i.positional(0))
		}, requestQuery, false,
			memorySpace,
		),
		apiOperation("memory history", "list changes to Core Memory notes that can still be undone with memory update", nil, http.MethodGet, func(invocation) string {
			return "/v1/memories/revisions"
		}, requestQuery, false,
			memorySpace,
		),
	)
	findingSpace := str("--space-id", "spaceId", "target Space UUID or \"me\" (default: \"me\")")
	commands = append(commands,
		apiOperation("finding list", "list active review findings in an authorized Space", nil, http.MethodGet, func(invocation) string {
			return "/v1/findings"
		}, requestQuery, false, append(pagingOptions(), findingSpace, str("--review-id", "reviewId", "filter by the originating review UUID"))...),
		apiOperation("finding graph get", "get Finding Graph nodes, edges, and supporting finding IDs for an authorized Space", nil, http.MethodGet, func(invocation) string {
			return "/v1/findings/graph"
		}, requestQuery, false, findingSpace),
		apiOperation("finding delete", "remove a finding from active use", []string{"finding-id"}, http.MethodDelete, func(i invocation) string {
			return "/v1/findings/" + escaped(i.positional(0))
		}, requestQuery, false, findingSpace),
	)
	commands = append(commands, caseHandoffCommands()...)
	commands = append(commands, recordCommands()...)
	commands = append(commands, taskCommands()...)
	commands = append(commands, playbookCommands()...)
	commands = append(commands, aliasCommands()...)
	commands = append(commands, suggestionCommands()...)
	commands = append(commands, completionCommand(), doctorCommand(), examplesCommand(), docsCommand())
	return enrichCommands(commands)
}

func enrichCommands(commands []*command) []*command {
	examples := map[string][]string{
		"review get":             {"epismo review get --review-id REVIEW_ID", "epismo review get --personal"},
		"review list":            {"epismo review list", "epismo review list --case-id CASE_ID --page-size 20"},
		"review run":             {`epismo review run --request '{"context":{"note":"Check this"}}'`, `epismo review run --file spec.pdf --playbook-id PLAYBOOK_ID`, `epismo review run --request @input.json --space-id me`},
		"file upload":            {"epismo file upload ./spec.pdf"},
		"file download":          {"epismo file download FILE_ID", "epismo file download FILE_ID --save-to ./spec.pdf"},
		"file delete":            {"epismo file delete FILE_ID"},
		"review job create":      {"epismo review job create --personal", "epismo review job create --case-id CASE_ID", `epismo review job create --text "Check this draft"`},
		"review job get":         {"epismo review job get JOB_ID"},
		"review job cancel":      {"epismo review job cancel JOB_ID"},
		"review act":             {"epismo review act REVIEW_ID --proposal-id PROPOSAL_ID --action create"},
		"playbook list":          {"epismo playbook list --query onboarding", "epismo -w acme playbook list onboarding"},
		"playbook create":        {`epismo playbook create --space-id me --definition '{"title":"Onboarding","checkpoints":[]}'`, "epismo playbook create --space-id me --request @playbook.json"},
		"case start":             {"epismo case start --space-id me --title 'Team invitation design'", "epismo case start --space-id me --version-id VERSION_ID"},
		"case update":            {`epismo case update CASE_ID --title 'Updated title' --lock-version 1`, `epismo case update CASE_ID --version-id VERSION_ID --lock-version 1`},
		"playbook access invite": {`epismo playbook access invite PLAYBOOK_ID --emails alice@example.com --role viewer`},
		"case access invite":     {`epismo case access invite CASE_ID --emails alice@example.com --role editor`},
		"access invitation accept": {
			`epismo access invitation accept TOKEN`,
			`epismo access invitation accept TOKEN --workspace-id WORKSPACE_ID`,
			`epismo access invitation accept TOKEN --workspace-id WORKSPACE_ID --team-id TEAM_ID`,
		},
		"case list":              {"epismo case list --assigned-to me --status open", "epismo case list --query 'release rollback'"},
		"case get":               {"epismo case get CASE_ID"},
		"case source link":       {"epismo case source link CASE_ID --url https://acme.slack.com/archives/C123/p1234567890123456", "epismo case source link CASE_ID --url https://discord.com/channels/123456789012345678/234567890123456789/345678901234567890"},
		"case source unlink":     {"epismo case source unlink CASE_ID SOURCE_ID"},
		"case source refresh":    {"epismo case source refresh CASE_ID SOURCE_ID"},
		"case source get":        {"epismo case source get CASE_ID SOURCE_ID"},
		"review feedback create": {"epismo review feedback create REVIEW_ID --content 'Evidence is missing'", "epismo review feedback create REVIEW_ID --verification-id VERIFICATION_ID --verdict incorrect"},
		"review feedback list":   {"epismo review feedback list REVIEW_ID"},
		"review feedback delete": {"epismo review feedback delete REVIEW_ID FEEDBACK_UUID"},
		"case handoff create":    {"epismo case handoff create SALES_CASE_ID --to-case-id ENGINEERING_CASE_ID", "epismo case handoff create ENGINEERING_CASE_ID --from-case-id SALES_CASE_ID"},
		"task set status":        {"epismo task set status TASK_ID --status approved --lock-version LOCK_VERSION"},
		"record append":          {`epismo record append CASE_ID --kind note --origin agent --content 'Goal: team invitations. Decision: reuse existing email flow. Open: expiry behavior. Next: inspect invitation code.'`, `epismo record append CASE_ID --kind note --origin agent --content 'Assessment: shared evidence is sufficient; see the cited results.'`, "epismo record append CASE_ID --request @record.json"},
		"record update":          {`epismo record update RECORD_ID --content 'Updated decision'`},
		"record delete":          {"epismo record delete RECORD_ID"},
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
	for _, token := range []string{" disconnect", " unlink", " archive", " delete", " remove", " revoke", " close", " discard", " cancel", " acl", " access set", " set status", "workspace clear"} {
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
	return []string{"login", "logout", "whoami", "workspace", "team", "case", "record", "task", "file", "review", "playbook", "suggestion", "token", "credit", "memory", "finding", "doctor", "examples", "completion", "docs", "update"}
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
		result["workspaceId"] = ctx.workspaceID()
		return result, nil
	}}
}

func examplesCommand() *command {
	return &command{Path: "examples", Summary: "show common Epismo workflows", Run: func(_ *app, _ invocation) (any, error) {
		return map[string]any{"examples": []any{"epismo login", "epismo case start --space-id me --title 'Team invitation design'", "epismo record append CASE_ID --kind note --origin agent --request @context.json", "epismo case list --assigned-to me --status open", "epismo case get CASE_ID", "epismo playbook list"}}, nil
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
		if workspaceID := ctx.workspaceID(); workspaceID != "" {
			effective = workspaceID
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
		defaultApplied := strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "" && strings.TrimSpace(a.options.Workspace) == "" && strings.TrimSpace(os.Getenv("EPISMO_WORKSPACE")) == ""
		return map[string]any{"auth": map[string]any{"mode": "oauth", "expiresAt": expires}, "user": map[string]any{"id": stringField(user, "sub"), "email": user["email"], "username": user["username"], "handle": handle, "accountId": accountID}, "defaultWorkspaceId": defaultID, "defaultWorkspaceApplied": defaultApplied, "effectiveWorkspaceId": effective, "workspaces": mapsToAny(workspaces)}, nil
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
		workspaceID = ctx.workspaceID()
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
	return apiOperation("team create", "create a team in the selected workspace", nil, http.MethodPost, staticEndpoint("/v1/teams"), requestBody, false, requiredOption(str("--name", "name", "team name")), str("--description", "description", "team description"), boolOption("--universal", "universal", "automatically include all current and future workspace members (owner/admin only)"))
}
func teamUpdateCommand() *command {
	return apiOperation("team update", "update a team you can access", []string{"team-id"}, http.MethodPatch, func(i invocation) string { return "/v1/teams/" + escaped(i.positional(0)) }, requestBody, false, str("--name", "name", "updated team name"), str("--description", "description", "updated team description"), boolOption("--universal", "universal", "automatically include all current and future workspace members (owner/admin only)"))
}

func teamMemberListCommand() *command {
	cmd := apiOperation("team member list", "list members across one or more teams", nil, http.MethodPost, staticEndpoint("/v1/teams/members/list"), requestBody, false, requiredOption(csv("--team-ids", "teamIds", "JSON array or comma-separated team ids")))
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
		return a.client.request(http.MethodPost, withWorkspace("/v1/teams/members/list", ctx.Workspace), ctx.Auth.AccessToken, map[string]any{"teamIds": ids})
	}
	return cmd
}

func teamMemberAddCommand() *command    { return teamMemberMutation("add", http.MethodPut) }
func teamMemberDeleteCommand() *command { return teamMemberMutation("delete", http.MethodDelete) }
func teamMemberUpdateCommand() *command {
	return &command{
		Path:    "team member update",
		Summary: "update a team member's responsibility",
		Args:    []string{"team-id", "user-id"},
		Options: []optionSpec{
			requiredOption(str("--responsibility", "responsibility", "member responsibility within the team (pass empty string to clear)")),
			workspaceIDOption(),
		},
		Safety: commandSafety{DryRun: true},
		Run: func(a *app, inv invocation) (any, error) {
			ctx, err := a.context()
			if err != nil {
				return nil, err
			}
			workspace := ctx.selectWorkspace(inv.text("workspaceId"))
			if (workspace != nil && *workspace == "") || (workspace == nil && strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "") {
				return nil, &Error{Code: "INVALID_INPUT", Message: "No workspace selected.", Hint: "Run `epismo workspace use <workspace-id>` first, or pass --workspace-id.", ExitCode: 1}
			}
			teamID := strings.TrimSpace(inv.positional(0))
			if teamID == "" {
				return nil, &Error{Code: "INVALID_INPUT", Message: "<team-id> is required.", ExitCode: 1}
			}
			userID := strings.TrimSpace(inv.positional(1))
			if userID == "" {
				return nil, &Error{Code: "INVALID_INPUT", Message: "<user-id> is required.", ExitCode: 1}
			}
			path := "/v1/teams/" + escaped(teamID) + "/members/" + escaped(userID)
			body := map[string]any{"responsibility": inv.text("responsibility")}
			return a.client.request(http.MethodPatch, withWorkspace(path, workspace), ctx.Auth.AccessToken, body)
		},
	}
}
func teamMemberMutation(name, method string) *command {
	return &command{Path: "team member " + name, Summary: name + " member(s) in a team", Args: []string{"team-id", "user-ids"}, Options: []optionSpec{workspaceIDOption()}, Safety: commandSafety{DryRun: true}, Run: func(a *app, inv invocation) (any, error) {
		teamID := strings.TrimSpace(inv.positional(0))
		if teamID == "" {
			return nil, &Error{Code: "INVALID_INPUT", Message: "<team-id> is required.", ExitCode: 1}
		}
		users, err := stringArray(inv.positional(1), "<user-ids>")
		if err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		workspace := ctx.selectWorkspace(inv.text("workspaceId"))
		if (workspace != nil && *workspace == "") || (workspace == nil && strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) == "") {
			return nil, &Error{Code: "INVALID_INPUT", Message: "No workspace selected.", Hint: "Run `epismo workspace use <workspace-id>` first, or pass --workspace-id.", ExitCode: 1}
		}
		path := "/v1/teams/" + escaped(teamID) + "/members"
		var body any
		if method == http.MethodPut {
			body = map[string]any{"userIds": users}
		} else {
			path += "?userIds=" + url.QueryEscape(strings.Join(users, ","))
		}
		return a.client.request(method, withWorkspace(path, workspace), ctx.Auth.AccessToken, body)
	}}
}

func creditBalanceCommand() *command {
	return apiOperation("credit balance", "show current credit balance", nil, http.MethodGet, staticEndpoint("/v1/credits"), requestNone, false)
}
func creditCheckoutCommand() *command {
	cmd := apiOperation("credit checkout", "start a credit purchase and get a checkout URL", nil, http.MethodPost, staticEndpoint("/v1/credits"), requestBody, false, requiredOption(integer("--quantity", "quantity", "Number of credits to add")))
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
		return a.client.request(http.MethodPost, withWorkspace("/v1/credits", ctx.Workspace), ctx.Auth.AccessToken, map[string]any{"quantity": quantity})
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
		body := map[string]any{}
		if workspace := ctx.selectWorkspace(stringField(payload, "workspaceId")); workspace != nil {
			if *workspace == "" {
				body["workspaceId"] = nil
			} else {
				body["workspaceId"] = *workspace
			}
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
		workspace := ctx.selectWorkspace(stringField(payload, "workspaceId"))
		return a.client.request(http.MethodGet, withWorkspace("/v1/cli/tokens", workspace), ctx.Auth.AccessToken, nil)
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
		workspace := ctx.selectWorkspace(stringField(payload, "workspaceId"))
		return a.client.request(http.MethodDelete, withWorkspace("/v1/cli/tokens/"+escaped(inv.positional(0)), workspace), ctx.Auth.AccessToken, nil)
	}
	return cmd
}
