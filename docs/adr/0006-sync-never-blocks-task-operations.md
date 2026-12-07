# 0006. Sync never blocks or fails a task operation

Date: recorded 2026-12-07; the decision predates this record.
Status: Accepted

## Context

Sync talks to the network. Task operations, especially typing in the TUI, must stay instant and must not fail because a remote is slow, offline or rejecting credentials.

## Decision

Every task change is committed locally right away; the push is debounced (`DefaultDebounceMs` = 3000) and flushed when the TUI exits or a CLI command finishes. Sync errors are recorded for the UI, scrubbed of the token, and appended to `~/.lazytodo/sync.log`; `lazytodo sync status` surfaces them. The task operation itself always succeeds or fails on its own merits.

## Consequences

- A user can be offline for a long time without noticing anything but `sync status`; conflicts are resolved later by the merge driver (ADR 0003).
- Code in `task` calls the `Syncer` after persisting and never returns its errors.

Source: comments on `gitsync.Service` and `Service.fail` in `internal/gitsync/service.go`; README "Git sync".
