# 0005. Delete archives; only purge removes data

Date: recorded 2026-12-07; the decision predates this record.
Status: Accepted

## Context

Deleting is the most common way to lose a task by accident, from the CLI, the TUI (`d`) or an agent driving the CLI.

## Decision

Every delete affordance archives the task (status `archived`, `archived_at` set). `restore` brings it back to an active status. Permanent removal happens only through `purge <id>` or `purge --all`, which ask for confirmation unless given `--yes`. The TUI never shows archived tasks; recovery is done from the CLI.

## Consequences

- Archived tasks are hidden from default listings, so "missing" tasks are usually in `list --status archived`.
- The OpenClaw skill tells agents to ask before purging; lazytodo itself does not enforce that.

Source: comment on `task.Service.Archive`; README "Archive, restore, purge" and "OpenClaw integration".
