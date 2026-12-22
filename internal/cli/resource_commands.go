package cli

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
)

func playbookCommands() []*command {
	page := pagingOptions()
	filters := append(pagingOptions(),
		boolOption("--archived", "archived", "list archived playbooks; omit a text query"),
		choice("--sharing-scope", "sharingScope", "filter sharing scope within readable resources", "only_me", "shared", "anyone"),
		str("--assigned-to", "assignedTo", "filter by Maintainer account"),
		choice("--category", "category", "playbook category", "productivity", "programming", "design", "sales", "marketing", "operations", "learning"),
		choice("--resource-kind", "resourceKind", "resource kind; omit a text query", "skill", "mcp", "cli", "api", "plugin", "graph", "document", "agent", "custom"),
		str("--resource-ref", "resourceRef", "resource reference; omit a text query"),
	)
	search := publicApiOperation("playbook search", "search readable playbooks, including pb: alias references; a text query requires login", nil, http.MethodGet, staticEndpoint("/v1/playbooks"), requestQuery, append(filters, str("--query", "query", "full-text query or pb: alias reference"))...)
	list := publicApiOperation("playbook list", "list readable playbooks, most recently updated first; public playbooks work without login", nil, http.MethodGet, staticEndpoint("/v1/playbooks"), requestQuery, filters...)
	resourceList := apiOperation("playbook resource list", "list resource references used by readable playbooks", nil, http.MethodGet, staticEndpoint("/v1/playbook-resources"), requestQuery, false, append(pagingOptions(),
		choice("--kind", "kind", "resource kind", "skill", "mcp", "cli", "api", "plugin", "graph", "document", "agent", "custom"),
		choice("--category", "category", "playbook category", "productivity", "programming", "design", "sales", "marketing", "operations", "learning"),
		choice("--sharing-scope", "sharingScope", "filter sharing scope within readable resources", "only_me", "shared", "anyone"),
		str("--assigned-to", "assignedTo", "filter by Maintainer account"),
	)...)
	create := apiOperation("playbook create", "create a playbook and its first version", nil, http.MethodPost, staticEndpoint("/v1/playbooks"), requestBody, true, spaceOption(), object("--access", "access", "complete access JSON: visibility and viewer/editor grants keyed by membershipId, team UUID, or personal:EMAIL / personal:USER_UUID"), requiredOption(objectSource("--definition", "definition", "playbook definition JSON object")))
	copy := apiOperation("playbook copy", "create an independent copy of a readable published version", []string{"playbook-id"}, http.MethodPost, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/copies" }, requestBody, true, requiredOption(str("--source-version-id", "sourceVersionId", "published version to copy")), spaceOption(), str("--title", "title", "optional title for the copy"), object("--access", "access", "complete access JSON: visibility and viewer/editor grants keyed by membershipId, team UUID, or personal:EMAIL / personal:USER_UUID"))
	copies := apiOperation("playbook copies list", "list readable independent copies", []string{"playbook-id"}, http.MethodGet, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/copies" }, requestQuery, false, page...)
	get := &command{Path: "playbook get", Summary: "get a playbook and its latest immutable version", Args: []string{"playbook-id-or-ref"}, Run: func(a *app, inv invocation) (any, error) {
		id := strings.TrimSpace(inv.positional(0))
		readContext := a.publicReadContext
		lower := strings.ToLower(id)
		if strings.HasPrefix(lower, "pb:") || strings.HasPrefix(lower, "playbook:") {
			readContext = a.context
		}
		ctx, err := readContext()
		if err != nil {
			return nil, err
		}
		return a.client.request(http.MethodGet, withWorkspace("/v1/playbooks/"+escaped(id), ctx.Workspace), ctx.Auth.AccessToken, nil)
	}}
	versionList := apiOperation("playbook version list", "list versions", []string{"playbook-id"}, http.MethodGet, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/versions" }, requestQuery, false, page...)
	versionGet := apiOperation("playbook version get", "get one immutable version", []string{"playbook-id", "version-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/playbooks/" + escaped(i.positional(0)) + "/versions/" + escaped(i.positional(1))
	}, requestNone, false)
	versionArchive := apiOperation("playbook version archive", "archive a non-latest version", []string{"playbook-id", "version-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/playbooks/" + escaped(i.positional(0)) + "/versions/" + escaped(i.positional(1))
	}, requestBody, true)
	versionPublish := apiOperation("playbook version publish", "publish a version", []string{"playbook-id"}, http.MethodPost, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/versions" }, requestBody, true, requiredOption(str("--base-version-id", "baseVersionId", "current latest version ID")), requiredOption(objectSource("--definition", "definition", "new playbook definition JSON object")))
	draftGet := apiOperation("playbook draft get", "get the current draft", []string{"playbook-id"}, http.MethodGet, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/draft" }, requestNone, false)
	draftSave := apiOperation("playbook draft save", "create or overwrite the draft", []string{"playbook-id"}, http.MethodPut, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/draft" }, requestBody, false, defaultOption(integer("--base-revision", "baseRevision", "revision last read (0 for a new draft)"), 0), requiredOption(objectSource("--definition", "definition", "playbook definition JSON object")))
	draftDiscard := apiOperation("playbook draft discard", "discard the draft", []string{"playbook-id"}, http.MethodDelete, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/draft" }, requestBody, true)
	draftPublish := apiOperation("playbook draft publish", "publish the draft as a new version", []string{"playbook-id"}, http.MethodPost, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/draft/publish" }, requestBody, true, requiredOption(integer("--expected-draft-revision", "expectedDraftRevision", "draft revision last read and reviewed")))
	accessGet := apiOperation("playbook access get", "get visibility and viewer/editor grants", []string{"playbook-id"}, http.MethodGet, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/access" }, requestNone, false)
	accessSet := apiOperation("playbook access set", "replace visibility and additional viewer/editor grants; use transfer to move to another space", []string{"playbook-id"}, http.MethodPut, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/access" }, requestBody, true, requiredOption(object("--access", "access", "complete access JSON: visibility and viewer/editor grants keyed by membershipId, team UUID, or personal:EMAIL / personal:USER_UUID")))
	transfer := apiOperation("playbook transfer", "move to another space in the same workspace and preserve additional sharing", []string{"playbook-id"}, http.MethodPost, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/transfer" }, requestBody, true, requiredOption(spaceOption()))
	archive := apiOperation("playbook archive", "archive a playbook", []string{"playbook-id"}, http.MethodDelete, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) }, requestBody, true)
	restore := apiOperation("playbook restore", "restore an archived playbook with its existing versions and sharing; requires editing", []string{"playbook-id"}, http.MethodPost, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/restore" }, requestBody, true)
	assign := apiOperation("playbook assign", "assign playbook responsibility without changing ownership or access; requires ownership", []string{"playbook-id"}, http.MethodPatch, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/assignee" }, requestBody, true, requiredOption(str("--assigned-to", "assignedTo", "user who already has editing access and belongs to the owning workspace")))
	share := apiOperation("playbook share", "create a share link that redirects to the playbook page; playbook ACLs still apply", []string{"playbook-id"}, http.MethodPost, func(i invocation) string { return "/v1/playbooks/" + escaped(i.positional(0)) + "/share" }, requestBody, true)
	return []*command{search, list, resourceList, create, copy, copies, get, versionList, versionGet, versionArchive, versionPublish, draftGet, draftSave, draftDiscard, draftPublish, accessGet, accessSet, transfer, archive, restore, assign, share}
}

func aliasCommands() []*command {
	set := &command{Path: "playbook alias set", Summary: "set or rename the current owner's playbook alias; a public handle is required", Args: []string{"playbook-id", "alias"}, Options: []optionSpec{str("--owner-id", "ownerId", "alias owner Account ID")}, Input: &inputSpec{}, Safety: commandSafety{DryRun: true, IdempotencyKey: true}, Run: func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		payload["playbookId"] = inv.positional(0)
		payload["alias"] = inv.positional(1)
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		if err := addAliasOwner(a, ctx, payload); err != nil {
			return nil, err
		}
		return a.client.request(http.MethodPut, withWorkspace("/v1/aliases", ctx.Workspace), ctx.Auth.AccessToken, payload)
	}}
	list := apiOperation("playbook alias list", "list aliases, optionally for a playbook or an owner", nil, http.MethodGet,
		staticEndpoint("/v1/aliases"), requestQuery, false, append(pagingOptions(),
			str("--playbook-id", "playbookId", "filter by playbook ID"),
			str("--owner-id", "ownerId", "filter by alias owner Account ID"),
		)...)
	remove := &command{Path: "playbook alias delete", Summary: "delete an alias from the active namespace", Args: []string{"alias"}, Options: []optionSpec{str("--owner-id", "ownerId", "alias owner Account ID")}, Input: &inputSpec{}, Safety: commandSafety{DryRun: true, IdempotencyKey: true}, Run: func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		if err := addAliasOwner(a, ctx, payload); err != nil {
			return nil, err
		}
		return a.client.request(http.MethodDelete, withWorkspace("/v1/aliases/"+escaped(inv.positional(0)), ctx.Workspace), ctx.Auth.AccessToken, payload)
	}}
	return []*command{set, list, remove}
}

func addAliasOwner(a *app, ctx executionContext, payload map[string]any) error {
	if stringField(payload, "ownerId") != "" {
		return nil
	}
	if workspaceID := ctx.workspaceID(); workspaceID != "" {
		payload["ownerId"] = workspaceID
		return nil
	}
	// When EPISMO_TOKEN is used without an explicit workspace selection, let the
	// API resolve the token's default workspace (or personal account).
	if ctx.Workspace == nil && strings.TrimSpace(os.Getenv("EPISMO_TOKEN")) != "" {
		return nil
	}
	ownerID := ctx.Auth.AccountID
	if ownerID == "" {
		user, err := a.userInfo(ctx.Auth.AccessToken)
		if err != nil {
			return err
		}
		ownerID = stringField(user, "account_id")
	}
	if ownerID == "" {
		return &Error{Code: "ACCOUNT_ID_UNAVAILABLE", Message: "The authenticated user does not have a personal Account ID.", Hint: "Pass --owner-id explicitly, or run `epismo login` again.", ExitCode: 1}
	}
	payload["ownerId"] = ownerID
	return nil
}

func caseCommands() []*command {
	start := apiOperation("case start", "start a research, implementation, planning, or review effort; omit --version-id without a playbook. Reuse an existing case for the same goal, then save context with case record append", nil, http.MethodPost, staticEndpoint("/v1/cases"), requestBody, true, spaceOption(), str("--version-id", "versionId", "playbook version ID"), str("--title", "title", "case title"), object("--access", "access", "complete access JSON: visibility and viewer/editor grants keyed by membershipId, team UUID, or personal:EMAIL / personal:USER_UUID"))
	get := publicApiOperation("case get", "read saved case context before continuing; pass the case code (for example PANDA-317) or UUID. Check goals, constraints, decisions, artifacts, and next steps. Work readers receive the latest full review and review job; use review list --case-id for history. Public cases return published content without login; this does not restore an agent session", []string{"case-id"}, http.MethodGet, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) }, requestNone)
	list := publicApiOperation("case list", "find readable cases, including public cases without login, most recently updated first; match the intended goal before case get", nil, http.MethodGet, staticEndpoint("/v1/cases"), requestQuery, append(pagingOptions(), choice("--sharing-scope", "sharingScope", "filter sharing scope within readable cases", "only_me", "shared", "anyone"), str("--playbook-id", "playbookId", "only cases started from this playbook"), boolOption("--archived", "archived", "list archived cases for restore or deletion"), str("--assigned-to", "assignedTo", "only cases assigned to this account"), choice("--status", "status", "case status", "open", "completed", "cancelled"))...)
	views := apiOperation("case view list", "list saved views and their reusable queries; choose spaces when running case query", nil, http.MethodGet, staticEndpoint("/v1/case-views"), requestNone, false)
	query := apiOperation("case query", "query case rows using a saved view or inline filters; pass nextPage and closedAsOf to continue", nil, http.MethodPost, staticEndpoint("/v1/cases/query"), requestBody, false,
		csv("--space-ids", "spaceIds", "comma-separated Space UUIDs or me (default me)"),
		str("--view-id", "viewId", "saved view UUID from case view list; overrides --query"),
		object("--query", "query", "JSON query from case view list with filters, sorts, columns, columnsConfigured and closedPeriod"),
		str("--page", "page", "zero-based page number"),
		str("--closed-as-of", "closedAsOf", "closed-case reference timestamp from the previous response"),
		boolOption("--group-by-space", "groupBySpace", "group rows in requested Space order and include counts"))
	query.Safety.DryRun = false // Querying rows is a read-only POST.
	accessGet := apiOperation("case access get", "get a case's visibility and viewer/editor grants", []string{"case-id"}, http.MethodGet, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/access" }, requestNone, false)
	transfer := lockedMutation("case transfer", "move to another space in the same workspace and preserve additional sharing", "case-id", http.MethodPost, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/transfer" }, requiredOption(spaceOption()))
	accessSet := lockedMutation("case access set", "replace visibility and additional viewer/editor grants; use transfer to move to another space", "case-id", http.MethodPut, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/access" }, requiredOption(object("--access", "access", "complete access JSON: visibility and viewer/editor grants keyed by membershipId, team UUID, or personal:EMAIL / personal:USER_UUID")))
	share := apiOperation("case share", "create a share link that redirects to the case page; case ACLs still apply", []string{"case-id"}, http.MethodPost, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/share" }, requestBody, true)
	assign := lockedMutation("case assign", "change which account is responsible for a case", "case-id", http.MethodPatch, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/assignee" }, requiredOption(str("--assigned-to", "assignedTo", "account responsible for the case")))
	update := lockedMutation("case update", "update an open case's title or playbook selection", "case-id", http.MethodPatch, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) }, str("--title", "title", "case title"), str("--version-id", "versionId", "attach or replace a readable, non-archived playbook version; omit to preserve it, or use --request with versionId:null to remove it"))
	close := lockedMutation("case close", "close a case", "case-id", http.MethodPost, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/close" }, requiredOption(choice("--status", "status", "case status", "completed", "cancelled")), array("--records", "records", "JSON array of final records"))
	reopen := lockedMutation("case reopen", "reopen a closed case", "case-id", http.MethodPost, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/reopen" })
	archive := lockedMutation("case archive", "archive a case while retaining its work; requires editing", "case-id", http.MethodPost, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/archive" })
	restore := lockedMutation("case restore", "restore an archived case without changing status, sharing, or assignment; requires editing", "case-id", http.MethodPost, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/restore" })
	remove := lockedMutation("case delete", "permanently delete an archived case and its work; requires ownership", "case-id", http.MethodDelete, func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) })
	return []*command{start, get, list, views, query, accessGet, accessSet, transfer, share, assign, update, close, reopen, archive, restore, remove}
}

func caseHandoffCommands() []*command {
	handoff := apiOperation("case handoff create", "connect two distinct efforts so one case supplies context to another; switching agents on the same effort only needs case get", []string{"case-id"}, http.MethodPost, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/handoffs"
	}, requestBody, true,
		requiredOptionUnless(str("--to-case-id", "toCaseId", "case receiving work from case-id"), "--from-case-id"),
		str("--from-case-id", "_fromCaseId", "case handing work off to case-id; mutually exclusive with --to-case-id"),
	)
	handoff.Prepare = prepareCaseHandoff
	remove := apiOperation("case handoff remove", "remove a directed handoff from a receiving case", []string{"case-id", "handoff-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/handoffs/" + escaped(i.positional(1))
	}, requestBody, true)
	graph := publicApiOperation("case handoff graph get", "get a case handoff graph, or only the directly connected cases", []string{"case-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/handoff-graph"
	}, requestQuery, choice("--scope", "scope", "handoff scope", "self", "ancestors", "descendants", "neighbors", "connected"))
	candidates := apiOperation("case handoff candidates list", "list open cases this case may still be connected to", []string{"case-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/handoff-candidates"
	}, requestQuery, false, append(pagingOptions(), choice("--direction", "direction", "outgoing hands this case off; incoming receives a handoff", "outgoing", "incoming"))...)
	return []*command{handoff, commandAlias(handoff, "case handoff"), remove, commandAlias(remove, "case handoff delete"), graph, commandAlias(graph, "case handoff graph"), candidates, commandAlias(candidates, "case handoff candidate list")}
}

func commandAlias(canonical *command, path string) *command {
	alias := *canonical
	alias.Path = path
	alias.AliasFor = canonical.Path
	return &alias
}

func prepareCaseHandoff(inv invocation) (invocation, error) {
	hasTo := inv.Present["toCaseId"]
	hasFrom := inv.Present["_fromCaseId"]
	if hasTo && hasFrom {
		return invocation{}, &Error{
			Code:     "INVALID_ARGUMENT",
			Message:  "Options --to-case-id and --from-case-id are mutually exclusive.",
			Hint:     "Specify exactly one handoff direction.",
			ExitCode: 1,
		}
	}
	if !hasFrom {
		return inv, nil
	}

	// The API is anchored at the source case. For the reverse CLI form, move the
	// explicit source into the path and the positional case into the request body.
	values := make(map[string]any, len(inv.Values))
	for field, value := range inv.Values {
		values[field] = value
	}
	present := make(map[string]bool, len(inv.Present))
	for field, value := range inv.Present {
		present[field] = value
	}
	positionals := append([]string(nil), inv.Positionals...)
	positionals[0] = inv.text("_fromCaseId")
	values["toCaseId"] = inv.positional(0)
	present["toCaseId"] = true
	delete(values, "_fromCaseId")
	delete(present, "_fromCaseId")

	inv.Positionals = positionals
	inv.Values = values
	inv.Present = present
	return inv, nil
}

func caseTaskCommands() []*command {
	create := apiOperation("case task create", "create a work or approval task in a case", []string{"case-id"}, http.MethodPost, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/tasks"
	}, requestBody, true, requiredOption(choice("--kind", "kind", "task kind", "work", "approval")), requiredOption(str("--title", "title", "task title")), str("--instructions", "instructions", "task instructions"), str("--source-checkpoint-id", "sourceCheckpointId", "four-character checkpoint ID"), str("--assigned-to", "assignedTo", "task assignee"), str("--subject-record-id", "subjectRecordId", "record this APPROVAL task is checking"))
	listOptions := append(pagingOptions(), str("--assigned-to", "assignedTo", "assignee Account ID or me"), choice("--status", "status", "task status", "open", "completed", "cancelled", "approved", "rejected"))
	list := apiOperation("case task list", "list tasks in a case", []string{"case-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/tasks"
	}, requestQuery, false, listOptions...)
	return append([]*command{create, list}, caseTaskDetailCommands()...)
}

func caseTaskDetailCommands() []*command {
	get := apiOperation("case task get", "get a task", []string{"task-id"}, http.MethodGet, func(i invocation) string { return "/v1/tasks/" + escaped(i.positional(0)) }, requestNone, false)
	update := lockedMutation("case task update", "update editable task fields, including the assignee", "task-id", http.MethodPatch, func(i invocation) string { return "/v1/tasks/" + escaped(i.positional(0)) }, str("--title", "title", "task title"), str("--instructions", "instructions", "task instructions"), str("--assigned-to", "assignedTo", "account responsible for the task; empty string unassigns"))
	setStatus := lockedMutation("case task set status", "resolve work as completed/cancelled or approval as approved/rejected/cancelled; use open to reopen", "task-id", http.MethodPost, func(i invocation) string { return "/v1/tasks/" + escaped(i.positional(0)) + "/status" }, requiredOption(choice("--status", "status", "task status", "open", "completed", "cancelled", "approved", "rejected")), array("--records", "records", "JSON array of records to append with the transition"))
	return []*command{get, update, setStatus}
}

func runRecordMutationWithFiles(method string, endpoint func(invocation) string) func(*app, invocation) (any, error) {
	return func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		if err := resolveFileInputs(a, ctx, payload); err != nil {
			return nil, err
		}
		result, requestErr := a.client.request(method, withWorkspace(endpoint(inv), ctx.Workspace), ctx.Auth.AccessToken, payload)
		if requestErr != nil {
			var failure *Error
			if errors.As(requestErr, &failure) && failure.Retryable {
				if failure.Details == nil {
					failure.Details = map[string]any{}
				}
				failure.Details["idempotencyKey"] = payload["idempotencyKey"]
				failure.Hint = "Retry with the same --idempotency-key."
			}
		}
		return result, requestErr
	}
}

func caseRecordCommands() []*command {
	appendEndpoint := func(i invocation) string { return "/v1/cases/" + escaped(i.positional(0)) + "/records" }
	appendRecord := apiOperation("case record append", "save decisions, findings, feedback, or continuation context in an open case. kind is closed: note (commentary, an assessment, or a handoff), output (a durable deliverable), or agreement (a shared decision or commitment). activity is server-only. Use review job create --case-id for an on-demand Epismo AI review; it saves a review. Include goal, constraints, agreed decisions versus proposals, open questions, artifact references, and next step as relevant. Do not save secrets or raw transcripts", []string{"case-id"}, http.MethodPost, appendEndpoint, requestBody, true, str("--task-id", "taskId", "task this record belongs to"), str("--source-checkpoint-id", "sourceCheckpointId", "four-character checkpoint ID"), requiredOption(choice("--kind", "kind", "record kind", "note", "output", "agreement")), str("--content", "content", "record content"), object("--data", "data", "record data JSON object"), choice("--origin", "origin", "record origin", "user", "agent"), csv("--file", "_files", "comma-separated local file paths or uploaded file UUIDs to attach"))
	appendRecord.Run = runRecordMutationWithFiles(http.MethodPost, appendEndpoint)
	listOptions := append(pagingOptions(), choice("--scope", "scope", "handoff scope", "self", "ancestors", "descendants", "neighbors", "connected"), str("--task-id", "taskId", "task ID"), str("--created-by", "createdBy", "creator Account ID or me"), csv("--kinds", "kinds", "comma-separated record kinds (note, output, activity, agreement)"), csv("--origins", "origins", "comma-separated origins"), defaultOption(choice("--order", "order", "sort order", "asc", "desc"), "desc"))
	list := publicApiOperation("case record list", "read saved decisions and progress in a case; follow pagination for additional context and distinguish current decisions from superseded proposals", []string{"case-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/records"
	}, requestQuery, listOptions...)
	updateEndpoint := func(i invocation) string { return "/v1/records/" + escaped(i.positional(0)) }
	update := apiOperation("case record update", "edit a record you created. Kind, content, structured data, and attached files may change; task and provenance stay fixed", []string{"record-id"}, http.MethodPatch, updateEndpoint, requestBody, true, choice("--kind", "kind", "record kind", "note", "output", "agreement"), str("--content", "content", "record content"), object("--data", "data", "record data JSON object"), csv("--add-file", "_addFiles", "comma-separated local file paths or ready file UUIDs to attach"), csv("--remove-file", "removeFileIds", "comma-separated attached file UUIDs to remove from this record"))
	update.Run = runRecordMutationWithFiles(http.MethodPatch, updateEndpoint)
	deleteRecord := apiOperation("case record delete", "redact a record you created. The id remains as a tombstone for references", []string{"record-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/records/" + escaped(i.positional(0))
	}, requestBody, true)
	return []*command{appendRecord, list, update, deleteRecord}
}

func lockedMutation(path, summary, arg, method string, endpoint func(invocation) string, options ...optionSpec) *command {
	options = append(options, requiredOption(integer("--lock-version", "expectedLockVersion", "expected lock version")))
	return apiOperation(path, summary, []string{arg}, method, endpoint, requestBody, true, options...)
}

func taskCommands() []*command {
	create := apiOperation("task create", "create a work or approval task in a case", nil, http.MethodPost, func(i invocation) string {
		caseID := strings.TrimSpace(i.text("caseId"))
		return "/v1/cases/" + escaped(caseID) + "/tasks"
	}, requestBody, true, str("--case-id", "caseId", "case ID"), requiredOption(choice("--kind", "kind", "task kind", "work", "approval")), requiredOption(str("--title", "title", "task title")), str("--instructions", "instructions", "task instructions"), str("--source-checkpoint-id", "sourceCheckpointId", "four-character checkpoint ID"), str("--assigned-to", "assignedTo", "task assignee"), str("--subject-record-id", "subjectRecordId", "record this APPROVAL task is checking"))
	create.AliasFor = "case task create"
	create.Prepare = requireField("caseId", "Pass --case-id <case-id> or use `epismo case task create <case-id>`.")
	listOptions := append(pagingOptions(), str("--case-id", "caseId", "case ID"), str("--assigned-to", "assignedTo", "assignee Account ID or me"), choice("--status", "status", "task status", "open", "completed", "cancelled", "approved", "rejected"))
	list := &command{Path: "task list", Summary: "list your assigned tasks across cases", Options: listOptions, Input: &inputSpec{Help: "query-parameters JSON object, @file, or - for stdin"}, Run: func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		if err := defaultListActor(payload, "assignedTo", "caseId"); err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		return pagedRequest(a, http.MethodGet, "/v1/tasks", ctx, payload, "pageSize")
	}}
	details := caseTaskDetailCommands()
	return []*command{create, list, commandAlias(details[0], "task get"), commandAlias(details[1], "task update"), commandAlias(details[2], "task set status")}
}

func recordCommands() []*command {
	appendEndpoint := func(i invocation) string {
		caseID := strings.TrimSpace(i.text("caseId"))
		return "/v1/cases/" + escaped(caseID) + "/records"
	}
	appendRecord := apiOperation("record append", "append a record to a case", nil, http.MethodPost, appendEndpoint, requestBody, true, str("--case-id", "caseId", "case ID"), str("--task-id", "taskId", "task this record belongs to"), str("--source-checkpoint-id", "sourceCheckpointId", "four-character checkpoint ID"), requiredOption(choice("--kind", "kind", "record kind", "note", "output", "agreement")), str("--content", "content", "record content"), object("--data", "data", "record data JSON object"), choice("--origin", "origin", "record origin", "user", "agent"), csv("--file", "_files", "comma-separated local file paths or uploaded file UUIDs to attach"))
	appendRecord.Run = runRecordMutationWithFiles(http.MethodPost, appendEndpoint)
	appendRecord.AliasFor = "case record append"
	appendRecord.Prepare = requireField("caseId", "Pass --case-id <case-id> or use `epismo case record append <case-id>`.")
	listOptions := append(pagingOptions(), str("--case-id", "caseId", "case ID"), choice("--scope", "scope", "handoff scope", "self", "ancestors", "descendants", "neighbors", "connected"), str("--task-id", "taskId", "task ID"), str("--created-by", "createdBy", "creator Account ID or me"), csv("--kinds", "kinds", "comma-separated record kinds (note, output, activity, agreement)"), csv("--origins", "origins", "comma-separated origins"), defaultOption(choice("--order", "order", "sort order", "asc", "desc"), "desc"))
	list := publicApiOperation("record list", "list records in a case", nil, http.MethodGet, func(i invocation) string {
		caseID := strings.TrimSpace(i.text("caseId"))
		return "/v1/cases/" + escaped(caseID) + "/records"
	}, requestQuery, listOptions...)
	list.AliasFor = "case record list"
	list.Prepare = requireField("caseId", "Pass --case-id <case-id> or use `epismo case record list <case-id>`.")
	updateEndpoint := func(i invocation) string { return "/v1/records/" + escaped(i.positional(0)) }
	update := apiOperation("record update", "edit a record you created. Kind, content, structured data, and attached files may change; task and provenance stay fixed", []string{"record-id"}, http.MethodPatch, updateEndpoint, requestBody, true, choice("--kind", "kind", "record kind", "note", "output", "agreement"), str("--content", "content", "record content"), object("--data", "data", "record data JSON object"), csv("--add-file", "_addFiles", "comma-separated local file paths or ready file UUIDs to attach"), csv("--remove-file", "removeFileIds", "comma-separated attached file UUIDs to remove from this record"))
	update.Run = runRecordMutationWithFiles(http.MethodPatch, updateEndpoint)
	deleteRecord := apiOperation("record delete", "redact a record you created. The id remains as a tombstone for references", []string{"record-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/records/" + escaped(i.positional(0))
	}, requestBody, true)
	update.AliasFor = "case record update"
	deleteRecord.AliasFor = "case record delete"
	return []*command{appendRecord, list, update, deleteRecord}
}

// requireField reports an error naming the given hint when field is empty.
// The leading-positional-to-option conversion for these convenience commands
// already happens in normalizeConvenienceArgs before parsing, so by the time
// a command's Prepare hook runs, the option is either already populated or
// genuinely missing.
func requireField(field, hint string) func(invocation) (invocation, error) {
	return func(inv invocation) (invocation, error) {
		if strings.TrimSpace(inv.text(field)) == "" {
			return invocation{}, &Error{
				Code:     "INVALID_INPUT",
				Message:  fmt.Sprintf(`"%s" is required.`, field),
				Hint:     hint,
				ExitCode: 1,
			}
		}
		return inv, nil
	}
}

func suggestionCommands() []*command {
	create := apiOperation("suggestion create", "propose a change to a playbook against an immutable base version", nil, http.MethodPost, func(i invocation) string {
		playbookID := strings.TrimSpace(i.text("playbookId"))
		return "/v1/playbooks/" + escaped(playbookID) + "/suggestions"
	}, requestBody, true, str("--playbook-id", "playbookId", "playbook ID"), requiredOption(str("--base-version-id", "baseVersionId", "base version ID")), str("--target-checkpoint-id", "targetCheckpointId", "target checkpoint ID"), requiredOption(str("--title", "title", "suggestion title")), requiredOption(str("--content", "content", "suggestion content")))
	create.AliasFor = "playbook suggestion create"
	create.Prepare = requireField("playbookId", "Pass --playbook-id <playbook-id> or use `epismo playbook suggestion create <playbook-id>`.")
	listOptions := append(pagingOptions(), str("--playbook-id", "playbookId", "playbook ID"), str("--author-id", "authorId", "author Account ID or me"), choice("--view", "view", "suggestion view (inbox or sent)", "inbox", "sent"), csv("--statuses", "statuses", "comma-separated statuses"))
	list := apiOperation("suggestion list", "list suggestions across playbooks", nil, http.MethodGet, staticEndpoint("/v1/suggestions"), requestQuery, false, listOptions...)
	list.Run = func(a *app, inv invocation) (any, error) {
		payload, err := inv.payload(a)
		if err != nil {
			return nil, err
		}
		if err := defaultListActor(payload, "authorId", "playbookId", "view"); err != nil {
			return nil, err
		}
		ctx, err := a.context()
		if err != nil {
			return nil, err
		}
		return pagedRequest(a, http.MethodGet, "/v1/suggestions", ctx, payload, "pageSize")
	}
	details := playbookSuggestionDetailCommands()
	return []*command{create, commandAlias(details[0], "suggestion get"), list, commandAlias(details[1], "suggestion update"), commandAlias(details[2], "suggestion resolve")}
}

// Validate the merged flags and JSON before turning selectors into URL strings.
func defaultListActor(payload map[string]any, actor string, selectors ...string) error {
	selected := false
	for _, field := range append(selectors, actor) {
		value, present := payload[field]
		if !present {
			continue
		}
		s, ok := value.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return &Error{Code: "INVALID_INPUT", Message: fmt.Sprintf("%s must be a non-empty string.", field), ExitCode: 1}
		}
		selected = true
	}
	if !selected {
		payload[actor] = "me"
	}
	return nil
}

func playbookSuggestionCommands() []*command {
	create := apiOperation("playbook suggestion create", "propose a change to a playbook against an immutable base version", []string{"playbook-id"}, http.MethodPost, func(i invocation) string {
		return "/v1/playbooks/" + escaped(i.positional(0)) + "/suggestions"
	}, requestBody, true, requiredOption(str("--base-version-id", "baseVersionId", "base version ID")), str("--target-checkpoint-id", "targetCheckpointId", "target checkpoint ID"), requiredOption(str("--title", "title", "suggestion title")), requiredOption(str("--content", "content", "suggestion content")))
	listOptions := append(pagingOptions(), str("--author-id", "authorId", "author Account ID or me"), choice("--view", "view", "suggestion view (inbox or sent)", "inbox", "sent"), csv("--statuses", "statuses", "comma-separated statuses"))
	list := apiOperation("playbook suggestion list", "list suggestions for a playbook", []string{"playbook-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/playbooks/" + escaped(i.positional(0)) + "/suggestions"
	}, requestQuery, false, listOptions...)
	return append([]*command{create, list}, playbookSuggestionDetailCommands()...)
}

func playbookSuggestionDetailCommands() []*command {
	get := apiOperation("playbook suggestion get", "get a suggestion and its resolution state", []string{"suggestion-id"}, http.MethodGet, func(i invocation) string { return "/v1/suggestions/" + escaped(i.positional(0)) }, requestNone, false)
	update := apiOperation("playbook suggestion update", "edit your own open suggestion", []string{"suggestion-id"}, http.MethodPatch, func(i invocation) string { return "/v1/suggestions/" + escaped(i.positional(0)) }, requestBody, true, str("--title", "title", "suggestion title"), str("--content", "content", "suggestion content"))
	resolve := apiOperation("playbook suggestion resolve", "apply, decline, archive, or reopen a suggestion", []string{"suggestion-id"}, http.MethodPost, func(i invocation) string { return "/v1/suggestions/" + escaped(i.positional(0)) + "/resolve" }, requestBody, true, requiredOption(choice("--status", "status", "resolution status", "open", "applied", "declined", "archived")), str("--result-version-id", "resultVersionId", "version published from it"))
	return []*command{get, update, resolve}
}

func spaceOption() optionSpec {
	return str("--space-id", "spaceId", "destination Space UUID or \"me\"; required in a workspace and for transfers")
}
