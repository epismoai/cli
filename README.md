# Epismo CLI

Use [Epismo](https://epismo.ai) from your terminal, scripts, and AI agents. Save and resume shared work with cases, and use playbooks for reusable guidance.

## Install

macOS and Linux:

```sh
curl -fsSL https://epismo.ai/install.sh | sh
```

Windows PowerShell:

```powershell
irm https://epismo.ai/install.ps1 | iex
```

Or install with npm or Go:

```sh
npm install -g epismo
go install github.com/epismoai/cli/cmd/epismo@latest
```

Binaries and checksums are available from [GitHub Releases](https://github.com/epismoai/cli/releases). Run `epismo update` for update instructions for your installation.

## Quick start

```sh
epismo login
epismo workspace use acme # optional: select your workspace
epismo case start --owner me --title "Customer onboarding"
epismo case get CASE_ID
```

`epismo login` opens sign-in in your browser. Pass `--email you@example.com` to suggest which account to use. Public cases and playbooks can be browsed before login. Private work and writes require authentication.

When creating a case or playbook in a workspace, use `--owner me` for your
own Space or `--owner team:<name-or-id>` for a Team Space. In personal space,
omitting `--owner` selects your own account. Use `case transfer` or
`playbook transfer` to change the owner within the workspace while preserving
additional sharing.

## Find what you need

```sh
epismo --help
epismo case --help
epismo examples
```

Append `--help` to any command for its arguments and options.

- [CLI guide](https://epismo.ai/en/docs/cli): setup and everyday workflows.
- [Command reference](https://epismo.ai/en/docs/cli/reference): available commands and global options.
- [Cases guide](https://epismo.ai/en/docs/cli/cases): records, tasks, handoffs, reviews, and sharing. Start a personal review with `epismo review run --personal` and poll with `epismo review get --job-id JOB_ID`.

Use `epismo review get --review-id REVIEW_ID --include-previous` to compare a saved review with the preceding review, when available. Use `epismo finding graph get` to see nodes, edges, and their supporting finding IDs, and `epismo finding list` for finding details.

## Scripts and agents

Commands return JSON on stdout; errors and progress go to stderr. JSON input and output fields use `camelCase`, matching the REST API and MCP tools. Use `--output table` for interactive reading, or `--request @file.json` and `--request -` for JSON input from a file or stdin. `--request` supplies all request parameters; `case start --input` and `case update --input` supply only the case input values. On update, `--input` replaces the complete object. Attach or replace a playbook version on an open case with `case update CASE_ID --version-id VERSION_ID --lock-version N`, optionally with `--input`; the resulting input must satisfy the selected version’s schema. To remove the playbook, send an explicit null with `case update CASE_ID --request '{"versionId":null,"expectedLockVersion":3}'`, using the latest lock version. Omission preserves the current selection.

For automation, supply a token through `EPISMO_TOKEN`. Use `--workspace <id-or-handle>` or `EPISMO_WORKSPACE` to select a workspace. Pass `--workspace null` to select personal space for one command, or set `EPISMO_WORKSPACE=null` for a shell or job. Run `epismo doctor` to inspect your setup.

## Develop

The CLI is written in Go and its runtime uses only the standard library.

```sh
go test -race ./...
go vet ./...
go build ./cmd/epismo
```

The generated API snapshot lives in [`contracts/openapi.json`](contracts/openapi.json). Refresh it after an API deployment with `sh scripts/sync-openapi.sh`; do not edit it manually. Releases are built from semantic-version tags such as `v1.3.1`.

## License

[Apache License 2.0](LICENSE).
