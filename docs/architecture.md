# Architecture

One Go binary: a Cobra CLI with an optional Bubble Tea TUI, storing tasks as JSONL files and optionally syncing them through git. Terms are defined in `GLOSSARY.md`; the reasons behind each rule below are in the linked ADRs.

## Boundaries

- Dependencies point inward: `cli` and `ui` call `app`; `app` coordinates `domain`, `repository`, and `gitsync`; `domain` depends on nothing. Business rules, validation (`Space`, `Tag`), `Binding` resolution, `AgentMode` checks, and serialized storage/sync locking live in `internal/app`.
- `cli` never imports `ui`: `main.go` (and the compatibility entrypoint `cmd/lazytodo/main.go`) injects the TUI through `cli.Dependencies` ([ADR 0007](adr/0007-tui-injected-into-cli.md)).
- `app.Engine` shares its work mutex with `gitsync.Service` so local file writes, `git commit`, and `git merge` never race, while network operations (`fetch`, `push`) stay outside the work lock ([ADR 0006](adr/0006-sync-never-blocks-task-operations.md)).
- The work mutex covers one process. Code that reads or writes the store, or runs git on its working tree, also takes the cross-process lock (`Engine.lockStore` / `rlockStore`, `Service.lockWork`), held across the whole load-modify-save cycle. It is an advisory `flock` on the store's directory, so there is no lock file for `git add -A` to commit.
- User-facing behaviour (commands, flags, keybindings, sync rules, storage format) is documented in `README.md`, and the CLI surface for agents in `skills/lazytodo/SKILL.md`.

## State

| What | Where | Synced |
|---|---|---|
| Config: storage root, bindings, git sync settings | `~/.lazytodo/config.json` (or `$LAZYTODO_DIR/config.json`) | No |
| Task store | `~/.lazytodo/tasks.jsonl` by default; `<root>/lazytodo/tasks.jsonl` for a custom root; with sync, the root is the sync repository (default `~/.lazytodo/sync`) | Yes |
| Settings: layout and synced preferences | `settings.json` beside the task store | Yes |
| Sync log | `~/.lazytodo/sync.log` | No |
| Agent skill, embedded in the binary from `skills/lazytodo/SKILL.md` | `~/.claude/skills/lazytodo` and `~/.agents/skills/lazytodo`, written by `skill install` ([ADR 0011](adr/0011-skill-embedded-in-binary.md)) | No |
| Git token | `LAZYTODO_GIT_TOKEN` only (network git commands only) | No |

## Invariants

- A task's UID never changes and is exposed in CLI JSON; commands accept either short ID or UID ([ADR 0002](adr/0002-uid-identifies-tasks.md), [ADR 0010](adr/0010-agent-mode-binary-guard.md)).
- Delete archives; only `purge` removes data ([ADR 0005](adr/0005-delete-archives-purge-removes.md)).
- The store is clean-slate JSONL v5 (`Space`, `Tags`, `Notes`), one task per line ([ADR 0008](adr/0008-space-tag-notes-domain-model.md)).
- Tasks merge field by field against `base` via `lazytodo sync merge-driver`, and `settings.json` merges via `lazytodo sync merge-settings` ([ADR 0003](adr/0003-git-sync-with-custom-merge-driver.md), [ADR 0009](adr/0009-field-level-three-way-task-merge.md)).
- The git token lives only in the environment, is scrubbed from errors/logs, and is never passed to local git commands ([ADR 0004](adr/0004-git-token-from-environment-only.md)).
- `LAZYTODO_AGENT_MODE=1` enforces a hard binary guard against irreversible and machine-reconfiguring commands ([ADR 0010](adr/0010-agent-mode-binary-guard.md)).
- A sync problem never fails a task operation ([ADR 0006](adr/0006-sync-never-blocks-task-operations.md)).
