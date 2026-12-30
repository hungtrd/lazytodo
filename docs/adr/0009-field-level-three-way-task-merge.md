# 0009. Field-level three-way merge for tasks and LWW merge for settings

Date: 2026-12-14
Status: Proposed

## Context

`docs/adr/0003-git-sync-with-custom-merge-driver.md` merged tasks using whole-task last-write-wins (LWW) based on `updated_at`, and only registered the merge driver for `tasks.jsonl`. With multi-machine usage and coding agents appending `notes` or updating `status` while the user edits `tags` or `space` on another machine, whole-task LWW silently drops non-conflicting edits on the older side. Furthermore, concurrent edits to synced `settings.json` (such as toggling layout) caused unresolvable git merge conflicts that broke sync permanently.

## Decision

Extend the git merge driver (`lazytodo sync merge-driver`) to perform **field-level three-way merging** using the `base`, `ours`, and `theirs` revisions that git already supplies — requiring no per-field timestamps in `tasks.jsonl`:

- **Scalar fields** (`content`, `status`, `space`, `is_starred`, `started_at`, `archived_at`): if only one side differs from `base`, keep that change; if both sides changed the same field to different values, take the value from the task with the later `updated_at` (with deterministic UID/tie-break fallback).
- **Tags** (`tags`): compute additions (`side - base`) and removals (`base - side`) for both sides; keep tags added by either side unless explicitly removed, applying deterministic set reconciliation (`(base ∪ addedOurs ∪ addedTheirs) \ (removedOurs ∪ removedTheirs)`), sorted and deduplicated.
- **Notes** (`notes`): merge paragraph by paragraph (split on blank lines, `domain.MergeNotes`). Paragraphs added by either side survive wherever they were added, a paragraph removed by either side stays removed, and only a paragraph rewritten by both sides falls back to the later `updated_at`. *Amended 2026-12-30:* the first version only combined notes when both sides started with `base` as a prefix. One earlier merge breaks that (it can place an older note before the other side's), so the next merge silently dropped notes.
- **Purge vs edit** and **short Id renumbering**: unchanged from ADR 0003 and ADR 0002 (an edit beats a purge; colliding short IDs are renumbered deterministically in UID order).
- **Settings** (`settings.json`): route `lazytodo/settings.json` through a dedicated JSON merge driver (field-level LWW / file-level merge) so concurrent preference changes never wedge git sync.

### Considered options

- **Keep whole-task LWW (ADR 0003)**: simpler code, but drops concurrent agent notes or tag edits made on another machine before sync.
- **Per-field CRDT / timestamp metadata in JSONL**: avoids even same-field ambiguity, but bloats every JSONL line and complicates hand-inspection and diffs.

## Consequences

- Upon implementation, this supersedes the merge-resolution rules in `docs/adr/0003-git-sync-with-custom-merge-driver.md`.
- `domain.Task` contains a slice (`Tags []string`), so equality checks in merge logic must use a dedicated comparison helper rather than Go's `==`.
- Merge logic requires thorough table-driven tests covering disjoint edits, same-field conflicts, tag add/remove combinations, dual note appends, purge-vs-edit, and `settings.json` conflicts.
