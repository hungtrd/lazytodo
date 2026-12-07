---
name: verify
description: Prove a lazytodo change works. Use before reporting a change as done, and when asked to test or check a CLI command, the TUI, storage or git sync.
---

# verify

Run the checks for what changed, against the real binary or package, and report each command with its result.

## Always

```sh
gofmt -l .          # prints nothing when formatted
make test           # go test ./... -cover
```

## By area

| Changed | Check |
|---|---|
| A CLI command (`internal/cli`) | `go test ./internal/cli`, then run it for real in isolation (below), with `--json` where the command has it, and compare the output with `skills/lazytodo/SKILL.md` |
| TUI (`internal/ui`) | `go test ./internal/ui`; layout, styling or keybinding changes also need a manual `make ui` run in isolation, reported with what was checked |
| Task logic (`internal/task`, `internal/domain`) | `go test ./internal/task ./internal/domain` |
| Storage (`internal/repository/fs`) | `go test ./internal/repository/...`, including the legacy `tasks.json` reader tests, so existing stores still load |
| Git sync (`internal/gitsync`, `lazytodo sync`) | `go test ./internal/gitsync` (tests use a bare repo under `t.TempDir()` and skip without `git`: report a skip as a skip); for a real run, `sync init` against a local bare repo in isolation |
| Version stamping | `VERSION=v0.0.0-test make build && ./lazytodo version` |

## Isolation

Point `HOME` at a temporary directory so `~/.lazytodo` (config, tasks, sync log) stays untouched:

```sh
export HOME=$(mktemp -d)
go run ./cmd/lazytodo create "check" && go run ./cmd/lazytodo list --json
```

For a git sync run, create the remote with `git init --bare "$HOME/remote.git"` and keep `LAZYTODO_GIT_TOKEN` unset.
