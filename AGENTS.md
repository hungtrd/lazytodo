# lazytodo

A todo manager: a scriptable Go CLI (Cobra) with an optional Bubble Tea kanban TUI. Tasks are stored as JSONL files and can sync through a git repository the user owns. `skills/lazytodo/SKILL.md` is the skill for coding agents (Claude Code, Codex, OpenCode, agy) *using* the CLI; update it with every change to the CLI surface.

## Commands

- `make run`: shows CLI help with `go run .`.
- `make ui`: starts the interactive TUI with `--ui`.
- `make build`: builds the `lazytodo` binary, stamping the version via `-ldflags` (override with `VERSION=v0.1.0 make build`).
- `make test`: runs `go test ./... -cover` across all packages.
- `make install`: installs the binary with the same version stamping as `make build`.
- `go test ./internal/ui`: runs one package's tests while iterating.

## Rules

- Run the binary against a temporary `HOME` (`export HOME=$(mktemp -d)`) so `~/.lazytodo` keeps the developer's real config and tasks.
- Keep changes narrowly scoped to the request. Unrelated dead code or problems you notice go into your report or `docs/backlog.md`, and the code stays as it is.
- When a request has more than one reading, name the readings and ask before choosing.
- Turn the request into a check before coding: a failing test for a bug, tests green before and after a refactor.
- Preserve keybindings and storage compatibility: read the relevant repository and UI paths before changing persistent behaviour.
- Keep git credentials in the environment only: `LAZYTODO_GIT_TOKEN` stays out of `config.json`, remote URLs, command lines and logs (`internal/gitsync/auth.go` and its tests assert this).

## Where things are

- Structure: read `docs/architecture.md` before adding a package, moving code between layers, or touching storage or sync.
- Conventions: read `docs/conventions.md` before writing code, tests, docs or commits.
- User-facing docs: `README.md` and `skills/lazytodo/SKILL.md` change in the same commit as the behaviour they describe.
- Terms: `GLOSSARY.md` (Id vs UID, archive vs purge, config vs settings). Update it when a term gets defined or renamed.
- Decisions: `docs/adr/` explains why storage, sync, auth and deletion work the way they do; read the relevant ADR before changing one of them. A new hard-to-reverse choice gets `docs/adr/NNNN-<slug>.md` from `.agents/templates/adr.md`.
- Lessons: read `docs/learnings/index.md`, when it exists, before starting. After a gotcha or a correction, add `docs/learnings/<topic>.md` and one line to the index. A lesson that repeats becomes a test, lint or script.
- Work in progress: `.scratch/<branch-slug>/spec.md` and `progress.md` (templates in `.agents/templates/`). Update `progress.md` before stopping; read it and `git diff` when resuming. Closing the work before merge: decisions become ADRs, terms go to `GLOSSARY.md`, `spec.md` moves to `docs/plans/<YYYY-MM-DD>-<branch-slug>.md` with its `Status:` set to implemented, and the `.scratch/<branch-slug>/` folder is deleted.
- Feature history: `docs/plans/` records why a feature was built the way it was. Current behaviour is the code and `docs/adr/`.
- Backlog: `docs/backlog.md`, one line per piece of work not started. Starting one moves it into a branch and `.scratch/`.
- Verification: the `verify` skill says how to prove a change works here.
- Skills, roles, workflows, evals: `.agents/README.md`.
