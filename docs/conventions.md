# Conventions

## Code

Use standard Go formatting (`gofmt`) and keep package names short and lowercase. Prefer focused files that match the existing layout, such as `update_input.go` for input-mode updates or `task_store.go` for filesystem task persistence. Keep UI rendering concerns in `internal/ui`, business logic in `internal/task`, and storage details behind repository interfaces (see `docs/architecture.md`). Use exported names only for cross-package APIs; keep helpers unexported when they are package-local.

## Tests

Use Go's standard `testing` package and focused `*_test.go` files. Favor table-driven tests for status parsing and command variants; use in-memory repositories or `t.TempDir()` for service, CLI, migration, and persistence tests, never developer data. Git sync tests build a bare repository under `t.TempDir()` and skip when `git` is unavailable. Run `make test` before submitting changes; the `verify` skill lists the checks per area.

## Commits and pull requests

Recent commits use short, imperative subjects, often prefixed by scope-style labels such as `Fix:`, `UX:`, `Layout:`, `Config:`, or `Docs:`. Keep subjects specific, for example `Fix: preserve star color on selected tasks`. Pull requests describe the user-visible change, list test commands run, link related issues when available, and include terminal screenshots or recordings for UI changes that affect layout, styling, or keybindings.

## Documentation

- `README.md` is the user-facing reference (commands, flags, keybindings, sync rules, storage format). A user-visible change updates it in the same commit.
- `skills/lazytodo/SKILL.md` is the CLI reference for agents using lazytodo. A change to a command, flag or JSON shape updates it in the same commit. `TestSkillMatchesCLI` checks its command table against the real commands and flags; JSON shapes and prose are not checked.
- A hard-to-reverse choice gets an ADR in `docs/adr/`; `docs/architecture.md` states the rule and links the ADR instead of repeating the reasons.
- Write docs in English, matching the code and commit history.
