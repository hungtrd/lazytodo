---
name: lazytodo
description: Manage tasks with the lazytodo CLI. Use when the user wants to add, find, update, finish or archive a todo, or asks what is left to do.
compatibility: Requires the lazytodo binary on PATH (macOS or Linux) and write access to ~/.lazytodo or the configured storage root.
---

# lazytodo

`lazytodo` is a command line task manager. Active tasks move through `todo`,
`doing`, and `done`; tasks saved for later live in `backlog`; deleted tasks go
to `archived` rather than disappearing. Tasks can belong to an optional
**Space** (e.g. `home`, `personal`, `work/iam`), carry zero or more **Tags**
(e.g. `bug`, `urgent`), and store multi-line **Notes**.

## Safety rules

- **`LAZYTODO_AGENT_MODE=1` is enforced by the binary.** When set, `purge`,
  `config set/reset`, `sync init/enable/disable`, `bind`, `unbind`,
  `skill install`, and `ui`/`--ui` fail immediately with error code `agent_mode_forbidden`.
- **Even without `LAZYTODO_AGENT_MODE=1`, never run `purge`, `config set/reset`,
  `sync init/enable/disable`, `bind`, `unbind`, or `skill install` without
  explicit user approval.**
- **Never read, print, echo, or copy `LAZYTODO_GIT_TOKEN`**, and do not inspect
  environment variables looking for it.
- `delete` is safe: it archives, and `restore` brings the task back.
- `backlog` and `archived` tasks are hidden from `list` unless `-s backlog`,
  `-s archived`, or `--all` is passed.

## Using the CLI

Always pass `--json`. Successful responses are JSON on `stdout`; errors are
structured JSON on `stderr` with a non-zero exit code:

```json
{
  "error": {
    "code": "unbound_directory",
    "message": "directory \"/path/to/repo\" is not bound to any space",
    "hint": "Run: lazytodo bind <space>"
  }
}
```

Prefer addressing tasks by their permanent **`uid`** (rather than short `id`)
for `show`, `edit`, `delete`, and `restore`, because git sync may renumber short
IDs across machines.

| Command | What it does |
| --- | --- |
| `lazytodo create <content> [--space <space> \| --here] [-t <tag,...>] [--due <expr>] [--notes <text>] [-s backlog\|todo\|doing\|done] [--star] --json` | Create a task. Aliases: `add`, `new`. `content` is stored verbatim. `--due` accepts `YYYY-MM-DD`, `YYYY-MM-DD HH:MM`, `today`, `tomorrow`, weekday, `+3d`, `+2h`. |
| `lazytodo list [-s <status>] [--all] [--space <space> \| --here] [-t <tag,...>] [--star] [--overdue] [--due-before <expr>] --json` | List active tasks (`todo`/`doing`/`done`); pass `-s backlog`, `-s archived`, or `--all` for others. `--space work` matches `work` and `work/*`; `--space none` matches unassigned tasks. Alias: `ls`. |
| `lazytodo show <id\|uid> --json` | Inspect one task in full, including `uid`, `due_at`, `completed_at`, and multi-line `notes`. Alias: `detail`. |
| `lazytodo search <query> [--space <space> \| --here] [-t <tag,...>] [-s <status>] [--star] [--overdue] [--due-before <expr>] [--all] --json` | Case-insensitive match across `content` and `notes`. |
| `lazytodo edit <id\|uid> [--content <text>] [-s <status>] [--space <space> \| --here \| --clear-space] [--due <expr> \| --clear-due] [--add-tag <t,...>] [--remove-tag <t,...>] [-t <t,...>] [--notes <text> \| --append-note <text> [--timestamp]] [--star \| --unstar] --json` | Update fields. Prefer `--add-tag`/`--remove-tag` and `--append-note` to avoid overwriting existing metadata. |
| `lazytodo delete <id\|uid> --yes --json` | Archive a task. Aliases: `del`, `rm`. |
| `lazytodo restore <id\|uid> [-s backlog\|todo\|doing\|done] --json` | Restore an archived task (defaults to `todo`). |
| `lazytodo spaces --json` | List non-archived spaces and task counts (includes backlog). |
| `lazytodo tags [--space <space> \| --here] --json` | List non-archived tags and task counts (includes backlog). |
| `lazytodo bindings --json` | Read-only list of directory-to-space bindings. |
| `lazytodo sync status --json` | Read-only check of git sync state. |
| `lazytodo sync pull --json` / `lazytodo sync now --json` | Pull remote updates or push pending commits against the configured remote. |
| `lazytodo version --json` | Version and build details of the running binary. |

Notes that will otherwise trip you up:

- **`delete` requires `--yes` whenever `--json` is passed.**
- **`lazytodo edit <id|uid>` with no field flags opens an interactive form** and
  is rejected in agent mode or without a terminal. Always pass at least one
  field flag.
- **Content is never parsed for `@space` or `#tag`**: strings like
  `"Review PR #142 with @nam"` are kept verbatim. Always pass `--space` / `--tag`.
- **`--here` uses the directory binding configured by the user.** If it returns
  `unbound_directory`, suggest `lazytodo bind <space>` to the user instead of
  guessing a space name.
- **`storage_error` on a write while reads work usually means a sandbox is
  blocking the task store**, which lives outside the project. Request permission
  to run the command outside the sandbox; do not point `LAZYTODO_DIR` elsewhere,
  because that creates a separate, empty store.

## Output shape

`create`, `show`, `edit`, and `restore` return one object; `list` and `search`
return an array:

```json
{
  "id": "3",
  "uid": "22bf01a328953832",
  "content": "Fix auth timeout",
  "notes": "Reproduced on staging",
  "status": "done",
  "space": "work/iam",
  "tags": ["bug", "urgent"],
  "is_starred": true,
  "due_at": "2026-12-20 14:30",
  "started_at": 1786524500,
  "completed_at": 1786529000,
  "created_at": 1786524466,
  "updated_at": 1786524520
}
```

- `uid` is permanent; always use it for follow-up mutations.
- `due_at` is a canonical local string: `"YYYY-MM-DD"` (date-only, expires at
  23:59:59) or `"YYYY-MM-DD HH:MM"` (no seconds).
- `completed_at` is set automatically (Unix seconds) when a task moves into
  `done`, preserved when archived, and cleared when moved back to `backlog`,
  `todo`, or `doing`.
- `notes`, `space`, `tags`, `due_at`, `started_at`, `completed_at`,
  `updated_at`, and `archived_at` are omitted when unset.
- `delete` returns `{"archived_id": "3", "archived_uid": "22bf01a328953832"}`.

## Worked examples

```bash
# List active tasks for the repository bound to the current directory
lazytodo list --here --json

# Pick up a task by UID and record progress
lazytodo edit 22bf01a328953832 -s doing --append-note "Investigating Redis pool timeout" --json

# Finish it and add a tag without removing existing tags
lazytodo edit 22bf01a328953832 -s done --add-tag verified --append-note "Fixed in commit abc1234" --json

# Create a personal task explicitly in the home space
lazytodo create "Replace kitchen bulb" --space home -t buy --json
```
