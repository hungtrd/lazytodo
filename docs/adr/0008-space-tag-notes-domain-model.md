# 0008. Clean-slate v2 schema with Space, Tags, and Notes

Date: 2026-12-14
Status: Proposed

## Context

In v1 (`docs/adr/0001-jsonl-task-store.md`), a task carried only `content`, `status`, `is_starred`, and timestamps, with no way to separate life areas (`work`, `personal`, `home`) and projects (`work/iam`, `personal/lazytodo`) or to let coding agents append progress notes without overwriting the short task title. Because v2 is a clean-slate architectural rewrite, carrying the v1–v4 migration code (`task_store_legacy.go`) and old schema quirks adds complexity with no remaining legacy installations to support.

## Decision

Keep one shared JSONL task store (`tasks.jsonl`) and one git sync repository, and introduce a clean-slate v2 schema (no legacy v1–v4 migration reader):

- **Space** (`space`, optional string, 0..1): a single primary grouping supporting lightweight `/` hierarchy (e.g. `home`, `personal`, `work/iam`). Normalized to lowercase, trimmed of leading/trailing `/`, restricted to `[a-z0-9-_/]` (rejecting `//` and `..`). Filtering by `--space work` matches `work` and any `work/*` prefix on `/` boundaries without matching `workshop`; `--space none` matches unassigned tasks.
- **Tags** (`tags`, optional string array, 0..N): freeform cross-cutting labels normalized to lowercase `[a-z0-9-_]`, deduplicated and sorted. Multiple `--tag` filters use logical AND.
- **Notes** (`notes`, optional multi-line string): extended details, links, or progress updates kept separate from the short `content` title, with `--notes` (replace) and `--append-note` (append plain text separated by `\n\n`, inserting a timestamp only when explicitly requested).
- **Explicit flags only**: `space` and `tags` are set via explicit CLI flags or TUI fields, never silently stripped from `content`, so developer text like `"Review PR #142 with @nam"` is preserved verbatim.
- **Directory Bindings**: machine-local directory-to-space links live in `~/.lazytodo/config.json` (`bind`/`unbind`), matched by nearest ancestor directory and activated explicitly via `--here` (never silently filtering `list`).

### Considered options

- **Multiple physical task stores per area/project**: rejected because it prevents a single daily overview and fragments git sync across multiple repositories.
- **Tags only (no Space)**: rejected because tasks lose a single clear home separating work, personal, home, and coding-agent project backlogs.
- **Separate managed Area/Project registries (PARA)**: rejected as too heavy for fast CLI capture.
- **Inline `@space`/`#tag` parsing from `content`**: rejected because it collides with issue numbers (`#142`) and handles (`@user`) common in developer tasks.
- **Backward-compatible migration from v1–v4**: explicitly rejected for the v2 rewrite to keep the store codec minimal and clean.

## Consequences

- Upon implementation, this supersedes the schema version and legacy migration parts of `docs/adr/0001-jsonl-task-store.md` while keeping the JSONL one-task-per-line format.
- Existing v1–v4 task files are not migrated automatically by v2.
- Every task has a clean, predictable JSON shape for CLI users, coding agents, Raycast extensions, and future desktop apps.
