# Code Review - gh-95-patch-as-git

**Date**: 2026-12-27
**Branch**: gh-95-patch-as-git
**Base**: main
**Files Reviewed**: 21
**Review Rounds**: 1

## Summary

ADR-0049 is built in Python and Go. The new rules hold. No Python/Go difference that matters. The security review found two older parser bugs that this branch does not fix. They need ADR-0050.

## Review Rounds

### Round 1

**Issues found**: 5 | **Fixes applied**: 1

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | CRITICAL | `factory/patch.py:139`, `internal/patch/patch.go:226` | A `\ No newline` line inside a hunk joins two added lines after the secret scan. `publish` pushes it. Older than this branch. | security-reviewer (opus) | — | — |
| 2 | CRITICAL | `factory/patch.py:16`, `internal/patch/patch.go:39` | A hidden hunk rewrites a file that no content check judged, such as `tasks.md`. Older than this branch. | security-reviewer (opus) | — | — |
| 3 | WARNING | same lines as 2 | `check` passes a hidden protected path. `publish` refuses it now. `run-tests` applies it first. | security-reviewer (opus) | Note corrected | — |
| 4 | SUGGESTION | `internal/pycompat/pycompat.go:96` | Quoted characters newer than Python's Unicode tables print differently. | parity-reviewer (sonnet) | Note names "is printable" | orchestrator |
| 5 | SUGGESTION | `factory/publish.py` | A patch with file `src/d` and `src/d/e` passes `check` and fails `publish` with exit 5. Fails closed. | parity-reviewer (sonnet) | — | — |

Findings 1 and 2 are reproduced a second time by the orchestrator.

## Remaining Issues

- CRITICAL 1 and 2, WARNING 3: need a new parser rule. A check rule needs an approved ADR (ADR-0036). `docs/adr/0050-the-patch-parser-takes-only-what-git-diff-writes.md` is `Proposed`. The plan review also found the `"` header path, which ADR-0050 covers.
- SUGGESTION 5: `factory/publish.py`, exit 5 on a file/folder conflict. Nothing is pushed.
- No fixer agent exists in this project. One round only.

## Update 2026-12-28

Karsten approved ADR-0050. It is built in both programs. Findings 1 to 3 are fixed.

A second security review of the ADR-0050 change found: CRITICAL, a no-newline mark on a context line joins two lines (ADR-0051, proposed); WARNING, appended lines join a last line without a newline (ADR-0051); WARNING, a task can move inside `tasks.md` (ADR-0052, proposed); two SUGGESTIONs (huge hunk count, lone `old mode`). None is introduced by this branch.

Karsten approved ADR-0051 and ADR-0052 on 2026-12-28. Both are built. The two SUGGESTIONs remain.

A third security review found: CRITICAL, older than this branch, `publish` judged a line-end converted copy and pushed something else (fixed: `publish` runs the rows on its commit); WARNING, a very long path crashed Python (fixed); WARNING, two Git processes per file (fixed: one per step). Open: `run-tests` can see converted line ends.

The re-check found the three fixed, and two regressions of the fix, both fail closed: a folder that becomes a file was refused (WARNING), and a `../x` path crashed (SUGGESTION). Both are fixed and tested.

## Project Context Validation

Follows AGENTS.md: both programs, outside-in tests first, standard library only.

## Next Steps

- Approve or reject ADR-0050.
- Read the diff of each factory pull request until it is built.

---
Generated with Claude Code - bpf-review v1.10.0
