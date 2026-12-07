# Architecture

One Go binary: a Cobra CLI with an optional Bubble Tea TUI, storing tasks as files and optionally syncing them through git. Terms are defined in `GLOSSARY.md`; the reasons behind each rule below are in the linked ADRs.

## Boundaries

- Dependencies point inward: `cli` and `ui` call `task`; `task` talks to storage only through the `repository` interfaces; `domain` depends on nothing. A new feature puts business rules in `task`, storage details in `repository/fs`, and presentation in `cli` or `ui`.
- `cli` never imports `ui`: `cmd/lazytodo/main.go` injects the TUI through `cli.Dependencies` ([ADR 0007](adr/0007-tui-injected-into-cli.md)).
- `task` calls an optional `Syncer` after every persist; `gitsync` implements it and `cli` wires it in. Without one, storage is local only ([ADR 0006](adr/0006-sync-never-blocks-task-operations.md)).
- User-facing behaviour (commands, flags, keybindings, sync rules, storage format) is documented in `README.md`, and the CLI surface for agents in `skills/lazytodo/SKILL.md`.

## State

| What | Where | Synced |
|---|---|---|
| Config: storage root, git sync settings | `~/.lazytodo/config.json` | No |
| Task store | `~/.lazytodo/tasks.jsonl` by default; `<root>/lazytodo/tasks.jsonl` for a custom root; with sync, the root is the sync repository (default `~/.lazytodo/sync`) | Yes |
| Settings: layout and other preferences | `settings.json` beside the task store | Yes |
| Sync log | `~/.lazytodo/sync.log` | No |
| Git token | `LAZYTODO_GIT_TOKEN` only | No |

## Invariants

- A task's UID never changes; its short Id may change on sync. Matching across machines uses UID ([ADR 0002](adr/0002-uid-identifies-tasks.md)).
- Delete archives; only `purge` removes data ([ADR 0005](adr/0005-delete-archives-purge-removes.md)).
- The store is JSONL, one task per line, and older formats stay readable; a format change ships with a migration ([ADR 0001](adr/0001-jsonl-task-store.md)).
- The task store merges task by task through lazytodo's merge driver, never git's line merge ([ADR 0003](adr/0003-git-sync-with-custom-merge-driver.md)).
- The git token lives only in the environment and is scrubbed from errors ([ADR 0004](adr/0004-git-token-from-environment-only.md)).
- A sync problem never fails a task operation ([ADR 0006](adr/0006-sync-never-blocks-task-operations.md)).

## Gotchas

- An Id read before a sync can point at a different task after it.
- The merge driver path in the sync clone's git config is the binary that last ran a sync, so a sync through `go run` registers a temporary build. Run dev syncs only in an isolated `HOME`.
- Changing the storage root moves the existing task file; `--force` is only for replacing an existing destination file.
