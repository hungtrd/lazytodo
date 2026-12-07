# Backlog

Work not started yet, one line each: `- <slug>: <what and why>`. Starting one: create the branch, move the line's content into `.scratch/<branch-slug>/spec.md`, and delete the line.

Direction: grow lazytodo from a minimal todo manager into a daily developer tool in the spirit of `lazygit`, keyboard-first, with the CLI staying scriptable. Items are grouped by the order they were planned in; within a phase, order is free.

## Phase 1: CLI quick wins

- cli-done-start: `lazytodo done <id>` and `lazytodo start <id>` as shortcuts for `edit --status done|doing`; `start` sets `started_at`.
- tags: `#tag` syntax in content, stored on the task, with `list --tag` / `search --tag` and a TUI filter.
- due-dates: `due_at` with natural input (`today`, `tomorrow`, `friday`, `2026-10-30`); yellow when due soon, red when overdue.
- id-completion: complete task Ids in the existing `lazytodo completion` scripts (for `show`, `edit`, `delete`, `restore`, `purge`).

## Phase 2: TUI

- tui-filter: `/` opens a live (fuzzy) filter; `Esc` clears it.
- tui-detail: `Enter` or `o` opens a detail view with the full multi-line content, timestamps, tags and checklist.
- tui-archive-view: `A` opens archived tasks, with `r` to restore and `P` to purge (with confirmation, ADR 0005).
- tui-help-modal: `?` shows every keybinding in a modal instead of only the footer.
- tui-reorder: `Shift+J` / `Shift+K` reorders tasks within a column (needs a stored order that merges per task, ADR 0003).
- tui-bulk: visual mode `v` to select several tasks and move, tag or archive them together (`v` currently toggles layout: pick another key).
- tui-mouse: click to select a column or task, wheel to scroll.

## Phase 3: developer workflow

- standup: `lazytodo standup` prints a markdown report: done recently, doing, next.
- statusline: `lazytodo statusline` prints a short count (`[1 doing | 3 todo]`) for tmux or a shell prompt.
- time-tracking: record time from `doing` to `done` using `started_at`; optional Pomodoro timer in the TUI status bar.
- markdown-io: `lazytodo export --format markdown` and `lazytodo import TODO.md`.
- branch-context: link tasks to the current git branch of the working repository and show them when that branch is checked out.
- contexts: `@project` contexts (`@work`, `@personal`), optionally detected from the current repository.
- sync-doctor: `lazytodo sync doctor` checks remote reachability, token validity and merge driver registration.

## Later

- priority: P1 to P4 priorities beyond the binary star.
- subtasks: checklists inside a task with a `[2/5]` progress badge.
- themes: `dracula`, `catppuccin`, `nord`, `gruvbox`, `tokyonight`.
- keybindings-config: user keybinding overrides in `settings.json`.
