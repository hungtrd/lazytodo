# lazytodo

A terminal-first task manager with a scriptable Go CLI (Cobra) and an optional kanban TUI (Bubble Tea). Tasks live in a human-readable JSONL file, organize across hierarchical **Spaces** and **Tags**, support multi-line **Notes** and due dates/times, and sync between machines through a git repository you own.

![lazytodo kanban board TUI](docs/assets/tui-board.png)

## Features

- **Scriptable CLI + JSON contract**: every command supports `--json` (structured JSON on `stdout`, structured error envelopes on `stderr`) and permanent `uid` addressing alongside short sequential IDs.
- **Hierarchical Spaces & cross-cutting Tags**: group tasks by area or project (`home`, `work/iam`, `personal/blog`), attach zero or more `#tags`, and bind directories to Spaces with `lazytodo bind` + `--here`.
- **Multi-line Notes**: keep short task content verbatim (never parsed for `@space` or `#tag`) and attach unbounded notes with `--notes`, `--append-note [--timestamp]`, or `$EDITOR`.
- **Workflow statuses**: active board (`todo`, `doing`, `done`), a dedicated `backlog` for tasks saved for later, and reversible `archived` storage (`delete` archives; `purge` is the only permanent removal).
- **Due dates/times & completion tracking**: optional `due_at` supporting date-only (`YYYY-MM-DD`) or date + hour:minute (`YYYY-MM-DD HH:MM`, plus shortcuts like `today`, `tomorrow 09:00`, `fri`, `+3d`, `+2h`), `--overdue`/`--due-before` filters, and automatic `completed_at` timestamps.
- **Redesigned Bubble Tea TUI**: horizontal and vertical kanban layouts (`V`), viewport scrolling, Space Switcher (`p`), Live Filter (`/`), Backlog View (`B`), Archive View (`A`), Task Detail (`enter`), Create/Edit modal with `$EDITOR` and Esc discard confirmation, Undo (`u`), Yank (`y`/`Y`), and `NO_COLOR=1` support.
- **Field-level 3-way Git Sync**: custom git merge drivers for `tasks.jsonl` and `settings.json` so concurrent offline edits to different fields both survive cleanly.
- **Agent-safe mode**: `LAZYTODO_AGENT_MODE=1` is enforced directly by the binary to block destructive, config, sync setup, binding, and interactive UI commands; includes a skill for coding agents, installed with `lazytodo skill install`.

## Install

- **Quick install (macOS & Linux, no Go required)**:

  ```bash
  curl -fsSL https://tools.hung.rocks/lazytodo/install.sh | sh
  ```

  Optional overrides: `LAZYTODO_VERSION=v0.2.0` and `LAZYTODO_INSTALL_DIR=/usr/local/bin`.

- **Homebrew (macOS & Linux)**:

  ```bash
  brew install hungtrd/tap/lazytodo
  ```

- **Via `go install`** (Go 1.27.5+):

  ```bash
  go install go.hung.rocks/lazytodo@latest
  ```

- **From source**:

  ```bash
  git clone https://github.com/hungtrd/lazytodo.git
  cd lazytodo
  make install   # or: make build
  ```

## CLI

```bash
# Show help
lazytodo

# Create tasks (aliases: add, new)
lazytodo create "Buy milk" --space home -t errands
lazytodo create "Fix auth timeout" --space work/iam -t bug,urgent --due "tomorrow 14:30" --notes "Check Redis pool" --star
lazytodo create "Research Wails desktop wrapper" -s backlog --space personal/lazytodo

# List and search (alias: ls)
lazytodo list                                 # active tasks: todo, doing, done
lazytodo list --space work                    # matches work and work/*
lazytodo list --space none                    # unassigned (inbox) tasks
lazytodo list -s backlog                      # backlog tasks only
lazytodo list --all                           # include backlog and archived
lazytodo list --overdue                       # active overdue tasks
lazytodo list --due-before +3d                # tasks due within 3 days
lazytodo search "redis" --space work -t bug   # searches content and notes

# Inspect and edit (address by short ID, full UID, or >=8-char UID prefix)
lazytodo show 1                               # alias: detail
lazytodo edit 1 -s doing --add-tag backend --append-note "Reproduced on staging" --timestamp
lazytodo edit 1 --due "2026-12-25 18:00"
lazytodo edit 1 --clear-due --remove-tag urgent
lazytodo edit 1                               # no field flags: opens interactive edit form

# Explore spaces and tags (counts include backlog, exclude archived)
lazytodo spaces
lazytodo tags --space work

# Version and shell completion (bash, zsh, fish, powershell)
lazytodo version
lazytodo version --verbose
lazytodo completion zsh > "${fpath[1]}/_lazytodo"
```

### Directory bindings (`--here`)

Bind a project directory (or its git repository root) to a Space locally in `~/.lazytodo/config.json`, then pass `--here` from anywhere inside that directory tree:

```bash
lazytodo bind work/iam              # binds current git repo root (or cwd) to work/iam
lazytodo bind home ~/docs/home      # binds an explicit directory
lazytodo bindings                   # list configured bindings

lazytodo list --here
lazytodo create "Add rate limit" --here -t security
lazytodo ui --here

lazytodo unbind                     # remove binding for current directory
```

You can also set `LAZYTODO_SPACE` as a default fallback when neither `--space` nor `--here` is passed.

### Due dates and `completed_at`

- `due_at` accepts optional time precision without seconds:
  - Date-only: `2026-12-25`, `12-25` (current year), `today`, `tomorrow`/`tom`, weekdays (`mon`..`sun`), `+3d`, `+2w`. Expires at `23:59:59` local time.
  - Date + time: `"2026-12-25 14:30"`, `2026-12-25T14:30`, `"today 18:00"`, `"tomorrow 09:00"`, `"fri 17:00"`, `"+3d 12:00"`, `14:30` (today), `+2h`. Expires right after `HH:MM` local time.
- `completed_at` (Unix seconds) is set automatically when a task moves into `done`, preserved if that task is later archived, and cleared to `0` if reopened to `backlog`, `todo`, or `doing`.

### Backlog, archive, restore, and purge

`delete` (aliases: `del`, `rm`) archives a task instead of destroying it. Both `backlog` and `archived` tasks are hidden from default `lazytodo list` unless requested with `-s backlog`, `-s archived`, or `--all`.

```bash
lazytodo delete 1 --yes                # -> archived (reversible)
lazytodo restore 1                     # -> todo (use -s backlog|doing|done to choose)

lazytodo purge 1 --yes                 # permanent, cannot be undone
lazytodo purge --all --yes             # permanently remove every archived task
```

### JSON output

Pass `--json` to any command for machine-readable output. Lists return arrays, single-task commands return one object (never truncated), and errors return a structured JSON object on `stderr` with a non-zero exit code:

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

```json
{
  "error": {
    "code": "unbound_directory",
    "message": "directory \"/path/to/repo\" is not bound to any space",
    "hint": "Run: lazytodo bind <space>"
  }
}
```

### Interactive edit

Running `lazytodo edit <id|uid>` with no field flags opens the Bubble Tea form directly in the terminal to edit content, space, status, star, tags, due date/time, and multi-line notes (`ctrl+e` opens notes in `$VISUAL`/`$EDITOR`). `tab`/`shift+tab` navigates fields, `ctrl+s` saves, and `esc` prompts before discarding unsaved edits. Notes and tags added to the task by another process while the form is open are kept when you save. Outside a terminal (or under `LAZYTODO_AGENT_MODE=1`) it exits immediately with a structured error.

## Terminal UI

Open the interactive kanban TUI only when requested:

```bash
lazytodo ui                    # or: lazytodo --ui
lazytodo ui --space work/iam   # start filtered to a space
lazytodo ui --here             # start filtered to the current directory binding
```

The TUI uses ANSI 16 palette colors (adapting automatically to your terminal theme), degrades cleanly under `NO_COLOR=1`, and watches `tasks.jsonl` every second so external updates from the CLI or AI agents appear automatically without restarting.

![lazytodo task detail overlay](docs/assets/tui-detail.png)

### Keybindings

| Group | Key | Action |
| --- | --- | --- |
| **Navigation** | `j` / `k`, `↑` / `↓` | Move cursor down / up within a column or list |
| | `h` / `l`, `←` / `→` | Switch focused column (`Todo` / `Doing` / `Done`) |
| | `g` / `G` | Jump to top / bottom |
| | `ctrl+d` / `ctrl+u` | Half-page down / up |
| **Task actions** | `enter` / `o` | Open task detail overlay (`j`/`k`, `ctrl+d`/`ctrl+u`, `g`/`G` scroll notes; `space`/`b` toggle done/backlog) |
| | `n` | New task (prefills active Space; defaults to `backlog` in Backlog View) |
| | `e` | Edit task (`ctrl+e` opens notes in `$VISUAL`/`$EDITOR`) |
| | `space` / `x` | Toggle `done` (returns to `todo` if already `done`) |
| | `H` / `L`, `[` / `]` | Move task left / right across columns |
| | `s` | Toggle star (starred tasks sort to top) |
| | `b` | Defer task to `backlog` |
| | `d` / `backspace` / `delete` | Archive task |
| | `u` | Undo last archive, move, defer, or promote |
| | `y` / `Y` | Yank task content / short ID to clipboard |
| **Spaces & filter** | `p` | Open Space Switcher (`enter` includes sub-spaces, `tab` exact space) |
| | `/` | Live filter by text (content + notes) and `#tag` |
| | `esc` | Close overlay, clear active filter, or return to board |
| **Views & app** | `B` | Toggle Backlog View (`t`/`L` promotes to `todo`, `A` jumps to Archive) |
| | `A` | Toggle Archive View (`r` restores to `todo`, `R` picks status, `P` purges with confirmation, `B` jumps to Backlog) |
| | `,` | Open Settings & Git Sync modal (`1` General & Storage, `2` Bindings, `3` Git Sync & `sync.log`) |
| | `V` | Toggle horizontal / vertical board layout (persisted to `settings.json`) |
| | `ctrl+r` | Reload tasks from disk immediately |
| | `S` | Trigger git sync now |
| | `?` | Open keyboard shortcuts & build/version modal |
| | `q` / `ctrl+c` | Quit (board/views only for `q`; never quits while typing in an input) |

## Git sync

Store tasks in a git repository so they follow you across machines. Every write commits immediately; pushes are debounced and flushed when the TUI exits or a CLI command finishes.

```bash
# SSH remote (uses your existing SSH agent and keys)
lazytodo sync init git@github.com:you/lazytodo-data.git

# HTTPS remote (reads personal access token from the environment)
export LAZYTODO_GIT_TOKEN=github_pat_...
lazytodo sync init https://github.com/you/lazytodo-data.git

lazytodo sync status     # remote, branch, ahead/behind, dirty state, auth mode
lazytodo sync pull       # fetch and merge remote changes without pushing
lazytodo sync now        # commit, merge and push immediately
lazytodo sync disable    # stop automatic sync (files remain in place)
lazytodo sync enable     # resume automatic sync
```

Useful `sync init` flags: `--path <dir>` (default `~/.lazytodo/sync`), `--branch <name>` (default `main`), `--remote <name>` (default `origin`), and `--token-user <user>` (use `oauth2` for GitLab). Running `sync init` on a second machine that already has local tasks merges them cleanly instead of failing.

### Field-level 3-way conflict resolution

`sync init` registers custom git merge drivers for both `lazytodo/tasks.jsonl` and `lazytodo/settings.json`:

- **Disjoint field edits survive**: editing `due_at` on machine A while changing `status` or `space` on machine B preserves both changes.
- **Tags reconcile add/remove**: concurrent tag additions and removals are computed against the common ancestor.
- **Notes merge by paragraph**: paragraphs added on either machine survive, wherever they were added; only when both rewrote the same paragraph does the newer edit win.
- **Same-field conflicts**: the newer `updated_at` wins, with deterministic commutative tie-breaks.
- **Edits beat purges**: a task purged on one machine survives if edited on the other.
- **Short ID collisions**: offline tasks assigned the same short ID are both kept and one is deterministically renumbered (permanent `uid` is preserved).
- **Settings**: `settings.json` uses 3-way field LWW merging so layout toggles never wedge sync.

Sync failures never block local task operations; errors are logged to `~/.lazytodo/sync.log` and surfaced in `lazytodo sync status` and the TUI status bar.

### Personal access tokens

`LAZYTODO_GIT_TOKEN` is read exclusively from the environment. `lazytodo` never writes it to `config.json`, never embeds it in remote URLs, and never passes it on command lines: git receives it via an ephemeral credential helper only for HTTPS network operations.

On GitHub, create a **fine-grained** personal access token scoped to **Only select repositories** (just your data repo) with **Contents: Read and write** and nothing else.

## AI coding agents

The binary ships with a skill that teaches coding agents the CLI workflow and JSON contract. Install it once, and again after upgrading lazytodo:

```bash
lazytodo skill install                  # every supported agent
lazytodo skill install --agent claude   # ~/.claude/skills (or $CLAUDE_CONFIG_DIR/skills)
lazytodo skill install --agent codex    # ~/.agents/skills, shared by Codex, OpenCode and Antigravity CLI (agy)
lazytodo skill status                   # not installed, current, outdated, or modified
lazytodo skill print                    # SKILL.md on stdout, for any other agent
```

`install` refuses to replace a skill you edited or that lazytodo did not write; pass `--force` to replace it. When working on lazytodo itself, link the checkout instead: `ln -s "$(pwd)/skills/lazytodo" ~/.claude/skills/lazytodo`.

Tasks live outside your project, so an agent sandbox may allow `list` but block `create` and `edit`. For Codex in `workspace-write` mode, add the store to `~/.codex/config.toml` (use your own storage root if you changed it):

```toml
[sandbox_workspace_write]
writable_roots = ["/Users/you/.lazytodo"]
```

Set `LAZYTODO_AGENT_MODE=1` in an agent's environment to enforce a hard safety boundary inside the binary itself. Under agent mode, `purge`, `config set/reset`, `sync init/enable/disable`, `bind`, `unbind`, `skill install`, `ui`/`--ui`, and flagless interactive `edit` fail immediately with error code `agent_mode_forbidden`, while read/create/edit/archive/restore/sync-pull/sync-now remain available.

## Persistence & Config

- **Config** (machine-local, never synced): `~/.lazytodo/config.json` — holds `storage_root`, directory `bindings`, and non-secret `git` sync configuration.
- **Task store**: defaults to `~/.lazytodo/tasks.jsonl`. With a custom storage root (or git sync), files live under `<storage-root>/lazytodo/tasks.jsonl` and `<storage-root>/lazytodo/settings.json`.
- **Settings** (synced alongside tasks): `settings.json` stores portable preferences such as board layout (`vertical`).

```bash
lazytodo config get
lazytodo config get storage-root
lazytodo config set storage-root /mnt/data     # migrates tasks.jsonl & settings.json
lazytodo config reset storage-root
```

### Storage format (JSONL v5)

Tasks are persisted as clean-slate JSONL schema version 5: a header line with the version and ID counter, followed by one task JSON object per line sorted by ID:

```jsonl
{"version":5,"next_id":3}
{"id":"1","uid":"22bf01a328953832","content":"Buy milk","status":"todo","space":"home","tags":["errands"],"is_starred":false,"due_at":"2026-12-20","created_at":1786524464}
{"id":"2","uid":"14fb72495d3e10cc","content":"Fix auth timeout","notes":"Check Redis pool","status":"doing","space":"work/iam","tags":["bug","urgent"],"is_starred":true,"due_at":"2026-12-18 14:30","started_at":1786524500,"created_at":1786524466,"updated_at":1786524500}
```

### Concurrent use

The CLI, the TUI and several agents can use the same store at once on one machine: each change locks the store, so parallel writes queue instead of overwriting each other. A command that waits more than 30 seconds fails with a storage error and changes nothing. The lock covers macOS and Linux; network filesystems without `flock` support work without it.

## Environment variables

| Variable | Purpose |
| --- | --- |
| `LAZYTODO_DIR` | Override the default `~/.lazytodo` config/data directory |
| `LAZYTODO_SPACE` | Default Space used when neither `--space` nor `--here` is passed |
| `LAZYTODO_AGENT_MODE` | Set to `1` to block destructive, config, sync setup, binding, and UI commands |
| `LAZYTODO_GIT_TOKEN` | Personal access token for HTTPS git sync (environment only) |
| `VISUAL` / `EDITOR` | External editor launched by `ctrl+e` in the TUI notes editor |
| `NO_COLOR` / `CLICOLOR_FORCE` | Disable ANSI color or force ANSI color on non-TTY CLI output |

## Development

See `AGENTS.md` for build/test commands and project rules, `docs/architecture.md` and `docs/adr/` for design decisions, `docs/conventions.md` for coding/commit conventions, `GLOSSARY.md` for domain terminology, and `docs/backlog.md` for planned work.

## License

MIT
