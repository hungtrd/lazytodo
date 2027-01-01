# 0011. Embed the agent skill in the binary

Date: 2026-12-31
Status: Accepted

## Context

The agent skill could only be installed by linking or copying `skills/lazytodo` from a clone. People who install lazytodo with Homebrew or `install.sh` have only the binary, and a copy taken from the repository can describe a different version of the CLI.

## Decision

- `skills/lazytodo/SKILL.md` stays the single source and is compiled in with `go:embed`. `lazytodo skill install`, `status` and `print` work offline and always match the running version.
- `install` writes to `~/.claude/skills` (Claude Code, honouring `CLAUDE_CONFIG_DIR`) and `~/.agents/skills` (shared by Codex, OpenCode and agy).
- Installed files end with an HTML comment holding a SHA-256 of the content. A matching checksum means an untouched copy from another version, which is updated without asking. Anything else counts as modified and needs `--force`.
- `--force` replaces a symlink instead of writing through it, so a linked checkout is never overwritten.
- `skill install` is blocked in agent mode, because it changes what the user's agents are told to do ([ADR 0010](0010-agent-mode-binary-guard.md)).
- `install.sh` and Homebrew only print a hint; they do not write to agent directories.

### Considered options

- **`npx skills add`**: needs Node and network access, and may install a skill newer than the binary.
- **Claude Code plugin**: covers only one of the supported agents.

## Consequences

- Upgrading the binary does not update installed skills; the user runs `skill install` again, and `skill status` reports `outdated`.
- The checksum line format must stay readable by later versions, or existing copies will be reported as modified.
