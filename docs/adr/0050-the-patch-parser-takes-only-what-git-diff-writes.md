# ADR-0050: The Patch Parser Takes Only What `git diff` Writes

- **Status:** Proposed
- **Date:** 2026-12-27
- **Design source:** `docs/factory/00-index.md`, section 12.8
- **First slice:** yes
- **Changes:** ADR-0049: adds parser rules it did not name.
- **Approved by:** not yet

## Context

The reviews of GH-95 found three more places where the parser and Git read a patch differently. All are reproduced with Git 2.98. The first two are older than ADR-0049. The patch is agent output, so it is untrusted.

1. **A `\ No newline at end of file` line inside a hunk.** Git joins the two added lines around it. The secret scan and the content rules see each half alone. `publish` pushes the joined line.
2. **A hidden file section.** A hunk header with a non-ASCII digit, or a second `\ No newline` line, ends a section for Git but not for the parser. Git then changes a file that the parser reads as added lines. If the patch also changes that file openly, `publish` pushes content that no check judged, such as a rewritten `tasks.md`.
3. **A `"` in a `diff --git` path.** On a change without hunks, Git uses a shorter name, which can be a protected file. `publish` refuses it. `check` passes it, and `run-tests` applies it.

## Decision

We refuse in the parser what `git diff` does not write. Both programs change together.

- A hunk header holds only ASCII digits.
- A `\ No newline` line stands only after the last line of its side (old or new) of a file's last hunk. It never repeats.
- A path in a `diff --git` line holds no `"`.

## Consequences

The checks then scan the same lines that Git writes, for these cases. A builder adds outside-in tests for each case on both programs.

Until then, a person must read the diff of each factory pull request before a merge, not only the file list and modes.

## Open Questions

None.
