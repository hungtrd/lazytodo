# .agents

Shared AI resources, independent of any one coding agent. After adding a skill or a role, run `~/.agents/skills/project-init/scaffold.sh .` to create the Claude Code symlinks and the per-harness adapters.

| Folder | What | Read by |
|---|---|---|
| `skills/<name>/SKILL.md` | Project-specific skills, `verify` first | Codex, OpenCode, agy directly; Claude Code through `.claude/skills/<name>` |
| `roles/<name>.md` | Role definitions (frontmatter: `name`, `description`, `readonly`) | Adapters in `.claude/agents`, `.codex/agents`, `.opencode/agents`, `.agents/agents` |
| `workflows/` | How roles and skills combine for bigger jobs | Agents, on request |
| `templates/` | `spec.md`, `progress.md`, `adr.md` | Agents, through AGENTS.md |
| `evals/` | Cases that show a skill still helps | You, after changing a skill, model or harness |
