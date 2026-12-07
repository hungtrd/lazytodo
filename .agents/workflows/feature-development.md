# Feature development

1. **Spec** (architect): read the code, write `.scratch/<branch-slug>/spec.md`; write an ADR for each hard-to-reverse decision.
2. **Implement** (implementer): code and tests within the spec; keep `.scratch/<branch-slug>/progress.md` current.
3. **Test** (tester): cover edge cases; run the `verify` skill.
4. **Review** (code-reviewer; add security-reviewer when it touches auth, input, storage or secrets).
5. **Close** (before merging): decisions into ADRs linked from the spec, terms into `GLOSSARY.md`, lessons into `docs/learnings/`, follow-ups into `docs/backlog.md`; move `spec.md` to `docs/plans/<YYYY-MM-DD>-<branch-slug>.md` with `Status: Implemented YYYY-MM-DD`; delete `.scratch/<branch-slug>/`.

Small changes skip steps 1 and 4. One agent doing the whole job, then a separate reviewer, is usually enough.
