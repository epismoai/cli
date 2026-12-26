package cli

import "net/http"

func accessInvitationCommands() []*command {
	emailsOpt := requiredOption(csv("--emails", "emails", "comma-separated recipient emails"))
	roleOpt := choice("--role", "role", "access role granted on acceptance (default viewer)", "viewer", "editor")

	playbookInvite := apiOperation("playbook access invite", "send email-bound external access invitations for a playbook", []string{"playbook-id"}, http.MethodPost, func(i invocation) string {
		return "/v1/playbooks/" + escaped(i.positional(0)) + "/access/invitations"
	}, requestBody, false, emailsOpt, roleOpt)
	playbookList := apiOperation("playbook access invitation list", "list pending invitations and active accepted external grants for a playbook", []string{"playbook-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/playbooks/" + escaped(i.positional(0)) + "/access/invitations"
	}, requestNone, false)
	playbookRevoke := apiOperation("playbook access invitation revoke", "revoke a pending invitation or immediately remove an accepted external grant on a playbook", []string{"playbook-id", "invitation-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/playbooks/" + escaped(i.positional(0)) + "/access/invitations/" + escaped(i.positional(1))
	}, requestNone, false)

	caseInvite := apiOperation("case access invite", "send email-bound external access invitations for a case", []string{"case-id"}, http.MethodPost, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/access/invitations"
	}, requestBody, false, emailsOpt, roleOpt)
	caseList := apiOperation("case access invitation list", "list pending invitations and active accepted external grants for a case", []string{"case-id"}, http.MethodGet, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/access/invitations"
	}, requestNone, false)
	caseRevoke := apiOperation("case access invitation revoke", "revoke a pending invitation or immediately remove an accepted external grant on a case", []string{"case-id", "invitation-id"}, http.MethodDelete, func(i invocation) string {
		return "/v1/cases/" + escaped(i.positional(0)) + "/access/invitations/" + escaped(i.positional(1))
	}, requestNone, false)

	get := apiOperationUnscoped("access invitation get", "preview an email-bound external access invitation by token", []string{"token"}, http.MethodGet, func(i invocation) string {
		return "/v1/access-invitations/" + escaped(i.positional(0))
	}, requestNone, false)
	accept := apiOperationUnscoped("access invitation accept", "accept an external access invitation into your personal space, workspace space, or one single-workspace team", []string{"token"}, http.MethodPost, func(i invocation) string {
		return "/v1/access-invitations/" + escaped(i.positional(0)) + "/accept"
	}, requestBody, false,
		str("--workspace-id", "workspaceId", "destination workspace UUID (omit to accept into your personal space)"),
		str("--team-id", "teamId", "destination single-workspace team UUID (requires --workspace-id)"),
	)

	return []*command{
		playbookInvite, playbookList, playbookRevoke,
		caseInvite, caseList, caseRevoke,
		get, accept,
	}
}
