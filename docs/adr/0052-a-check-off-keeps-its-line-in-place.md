# ADR-0052: A Check-Off Keeps Its Line in Place

- **Status:** Accepted
- **Date:** 2026-12-28
- **Design source:** `docs/factory/00-index.md`, section 12.8
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-28

## Context

A `build` run may only check off tasks in the approved `tasks.md`. The check pairs removed and added lines and ignores where they stand. A patch that removes `- [ ] one` at the top and adds `- [x] one` at the end passes `check` and `publish`. The approved plan is reordered. Reproduced on both programs.

## Decision

`build_scope` compares `tasks.md` before and after the patch, line by line. The line count must be equal. Each line must be unchanged or checked off at the same position. Both programs change together.

## Consequences

A `build` result can no longer move a task. Outside-in tests cover it on both programs.

## Open Questions

None.
