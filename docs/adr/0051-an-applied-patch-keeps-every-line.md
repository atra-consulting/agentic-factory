# ADR-0051: An Applied Patch Keeps Every Line

- **Status:** Proposed
- **Date:** 2026-12-28
- **Design source:** `docs/factory/00-index.md`, section 12.8
- **First slice:** yes
- **Approved by:** not yet

## Context

The security review of ADR-0050 found that Git can still join lines that the checks see apart. Reproduced with Git 2.98 on both programs. Both cases are older than ADR-0050.

1. A `\ No newline` mark on the last context line of a hunk, in the middle of a file. Git joins that line with the next one. `publish` pushes it. This can remove an approved task.
2. Lines appended after a last line that has no newline, without a mark. Git joins them to that line. The secret scan sees only the appended half.

The parser cannot see where a file ends. Refusing every mark on a context line would refuse real `git diff` output.

## Decision

After `check` applies the patch to the export, each file must have as many lines as before, plus the added lines, minus the removed lines. A last line without a newline counts as a line. Otherwise `patch_validation` fails. Both programs change together.

## Consequences

Every join loses a line, so the sum catches it. No second diff is needed. A builder adds outside-in tests for both cases.

Until then, a person must read the diff of each factory pull request before a merge.

## Open Questions

None.
