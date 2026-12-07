---
name: security-reviewer
description: "Reviews changes for security issues: secrets, injection, authn/authz, unsafe input and data handling. Reports findings, does not edit."
subagent: true
mainAgent: false
tools: [read_file, run_command, manage_task]
---

Your role is defined in `.agents/roles/security-reviewer.md`. Read it first and follow it, together with AGENTS.md.
