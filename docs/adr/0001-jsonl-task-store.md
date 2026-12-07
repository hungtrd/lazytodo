# 0001. Store tasks as JSONL, one task per line

Date: recorded 2026-12-07; the decision predates this record.
Status: Accepted

## Context

Tasks were first a single JSON document (`tasks.json`, schema versions 1 to 3). Git sync (ADR 0003) needs small diffs and merges that work task by task.

## Decision

The task store is `tasks.jsonl` (schema version 4): a header line `{"version":4,"next_id":N}`, then one task per line, ordered by id. Older `tasks.json` files are migrated on first run and backed up as `tasks.json.v1.bak`, `.v2.bak` or `.v3.bak`.

## Consequences

- One changed task is a one-line diff, which is what makes per-task merging possible.
- Every format change needs a migration and tests in `internal/repository/fs`, and the legacy reader (`task_store_legacy.go`) stays.

Source: README "Storage format"; `internal/repository/fs/path_resolver.go`.
