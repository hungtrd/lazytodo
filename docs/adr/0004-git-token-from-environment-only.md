# 0004. The git token comes only from LAZYTODO_GIT_TOKEN

Date: recorded 2026-12-07; the decision predates this record.
Status: Accepted

## Context

HTTPS remotes need a personal access token. Anywhere it is written (config, remote URL, command line, log) it can leak to other processes, backups or the sync repository itself.

## Decision

The token is read from `$LAZYTODO_GIT_TOKEN` and nothing else. It reaches git through a credential helper that expands the variable inside the git child process. It is never written to `config.json`, never embedded in the remote URL, never passed on a command line, and errors are scrubbed of it before they reach the sync log. `--token-user` sets the username paired with it (`oauth2` for GitLab).

## Consequences

- `internal/gitsync/auth.go` and its tests enforce this; a change that touches auth, logging or config keeps those tests green.
- Users scope the token themselves (README recommends a fine-grained token limited to the data repository).

Source: README "Personal access tokens"; `internal/gitsync/auth.go`; `Service.fail` in `internal/gitsync/service.go`.
