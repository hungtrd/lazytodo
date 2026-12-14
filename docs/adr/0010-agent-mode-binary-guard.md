# 0010. Expose UID in CLI contract and enforce Agent Mode in binary

Date: 2026-12-14
Status: Proposed

## Context

`docs/adr/0002-uid-identifies-tasks.md` kept `uid` internal and excluded it from CLI JSON output, forcing agents to rely on short `id`s that can be renumbered after git sync. At the same time, `docs/adr/0005-delete-archives-purge-removes.md` relied solely on prompt instructions in `skills/lazytodo/SKILL.md` to stop agents from running destructive or machine-reconfiguring commands (`purge`, `config set`, `sync init`). As agents take a more autonomous role — managing personal tasks and driving project backlogs — prompt-only guardrails and volatile short IDs are not enough.

## Decision

1. **Stable UID in CLI and JSON contract**:
   - Every task JSON payload includes both `id` (short handle for humans) and `uid` (permanent identity).
   - Every command that accepts a task identifier (`show`, `edit`, `delete`, `restore`, `purge`, etc.) accepts either the short `id` or the permanent `uid`. Agents and extensions (such as Raycast) should prefer `uid` for mutations.
   - When `--json` is set and a command fails, errors are emitted as structured JSON (`{"error":{"code":"...","message":"..."}}`) with a non-zero exit code.
2. **Binary-enforced Agent Mode (`LAZYTODO_AGENT_MODE=1`)**:
   - Controlled strictly via the environment variable `LAZYTODO_AGENT_MODE=1` (no CLI opt-out flag, so an agent cannot bypass an externally configured shell/harness policy).
   - **Blocked** (rejected with error code `agent_mode_forbidden`): `purge` (single and `--all`), `config set`, `config reset`, `sync init`, `sync enable`, `sync disable`, `bind`, `unbind`, and `--ui`.
   - **Allowed**: all read commands (`list`, `show`, `search`, `config get`, `sync status`, `version`), all reversible task mutations (`create`, `edit`, `delete`/archive, `restore`), and `sync now` against an already-configured remote.

### Considered options

- **Prompt-only safety rules in `SKILL.md`**: easy to maintain, but provides no hard boundary if an agent hallucinates or ignores instructions.
- **CLI flag `--agent` instead of environment variable**: rejected because an agent invoking the CLI could simply omit the flag.
- **Building an MCP server for agent integration**: deferred; CLI `--json` + universal Agent Skill works across Claude Code, Codex, OpenCode, agy, and OpenClaw with zero server setup.

## Consequences

- Upon implementation, this updates the JSON visibility note in `docs/adr/0002-uid-identifies-tasks.md` and strengthens the safety boundary noted in `docs/adr/0005-delete-archives-purge-removes.md`.
- `skills/lazytodo/SKILL.md` must document `uid` addressing, structured JSON errors, and `LAZYTODO_AGENT_MODE=1`.
- Non-agent human usage is unaffected unless `LAZYTODO_AGENT_MODE=1` is explicitly exported in the environment.
