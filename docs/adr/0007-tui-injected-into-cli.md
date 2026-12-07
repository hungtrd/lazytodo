# 0007. The CLI receives the TUI through injected dependencies

Date: recorded 2026-12-07; the decision predates this record.
Status: Accepted

## Context

The CLI is the main, scriptable surface and is tested heavily; the TUI needs a real terminal.

## Decision

`internal/cli` does not import `internal/ui`. `cmd/lazytodo/main.go` passes the TUI entry points (`ui.Run`, `ui.RunEditForm`) and the standard streams through `cli.Dependencies`.

## Consequences

- CLI tests run without a terminal, with fake runners and in-memory streams.
- New TUI entry points that the CLI needs are added to `cli.Dependencies`, not imported.

Source: comment on `EditFormRunner` in `internal/cli/root.go` ("injected so tests never need a terminal"); `cmd/lazytodo/main.go`.
