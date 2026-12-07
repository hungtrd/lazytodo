# 0003. Sync through the user's git repository, merged by a custom driver

Date: recorded 2026-12-07; the decision predates this record.
Status: Accepted

## Context

Tasks should follow the user between machines without a lazytodo server. Git's line-based merge does not understand tasks: concurrent edits to one task, or a purge on one machine and an edit on another, need task-level rules.

## Decision

`sync init` makes a git repository (default `~/.lazytodo/sync`) the storage root, registers `lazytodo/tasks.jsonl merge=lazytodo` in `.gitattributes`, and points `merge.lazytodo.driver` in the clone's git config at `lazytodo sync merge-driver` (re-registered on every sync). The driver merges per task:

- edited on one machine only: that edit wins;
- edited on both: the later `updated_at` wins;
- purged on one machine: the removal wins, unless the other machine edited the task meanwhile, in which case the edit is kept;
- the same short id on two different tasks: both kept, one renumbered (ADR 0002).

## Consequences

- The merge rules live in `internal/gitsync/merge.go` and its tests; changing them changes what users lose or keep.
- The driver path in git config is the binary that last synced, so a sync run from `go run` points it at a temporary build.

Source: README "Git sync" and "How conflicts are resolved"; `internal/gitsync/merge.go`; `internal/cli/sync.go`.
