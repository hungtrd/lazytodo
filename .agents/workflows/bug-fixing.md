# Bug fixing

1. **Reproduce** (tester): a failing test that shows the bug.
2. **Root cause**: find why, not just where; note it in `.scratch/<branch-slug>/progress.md`.
3. **Fix** (implementer): the smallest change that turns the test green; run the `verify` skill.
4. **Review** (code-reviewer): check the fix and look for the same bug elsewhere.
5. **Lesson**: if the bug came from a gotcha, add it to `docs/learnings/`. A bug fix without a `spec.md` leaves nothing in `docs/plans/`; delete `.scratch/<branch-slug>/` before merging.
