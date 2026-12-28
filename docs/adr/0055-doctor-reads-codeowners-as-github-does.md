# ADR-0055: `doctor` Reads CODEOWNERS as GitHub Does

- **Status:** Proposed
- **Date:** 2026-12-28
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 13.1 and 13.3
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-28

## Context

`doctor` can pass CODEOWNERS coverage where GitHub protects nothing. It reads patterns with shell globs, takes any word as an owner, falls through from an unreadable file to the next one and tests only three paths (GH-99). GitHub's rules are on its "About code owners" page.

## Decision

We follow GitHub's rules. Where they are unclear, we read against coverage.

- **File:** the first of `.github/CODEOWNERS`, `CODEOWNERS` and `docs/CODEOWNERS` in the commit counts. If it is not a regular file of at most 1,000,000 bytes of UTF-8, the check fails. A folder or submodule there also counts as present. No fallback.
- **Lines:** split at LF and drop one CR before it. Words split at space and tab. `#` starts a comment. A line fails the check when it has `!`, `[`, `\`, or another control or whitespace character before the comment.
- **Patterns:**
  - `*` and `?` stop at `/`. `?` is one character, and so is an invalid byte.
  - `**` crosses `/` only as a whole part, as in `a/**/b`. `**/` also matches no folder.
  - A pattern with `**` inside a part, or with an empty part (`/`, `a//b`), fails the check.
  - A leading or inner `/` anchors the pattern at the root. Else it matches at any depth.
  - A trailing `/` names a folder and covers all in it.
  - A last part without a wildcard names a file or a folder. A last part with one names a file only.
  - In a line without a valid owner, a last part with a wildcard also names a folder. So a line that removes owners is read widely.
- **Owners:** each in full `@[A-Za-z0-9][A-Za-z0-9_-]*`, `@[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+` or `[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`. A line with any other word names no owner. The last matching line wins.
- **Paths that need an owner:** `src/example.txt`, `src/a/example.txt`, `.factory/config.json`, `.factory/dod/build.md`, both factory workflows, the CODEOWNERS file, every committed file under `.factory/` and `.github/workflows/`, and every committed file that `build_paths` matches as the scope check matches it (search, ignore case). If the schema check reports a problem for `build_paths`, the row fails with `build_paths is not valid`.
- **Row:** the fixed paths in the order above, then committed files in Git's listing order, each once.
- Matching uses no regular expression, so no pattern can make it backtrack.

## Consequences

- A repo that passes today can fail. The row names at most 5 uncovered paths.
- `apps/` and `/src` now cover what they cover on GitHub.
- **Not covered:** whether an owner exists and has write access. That stays "cannot verify here".
- **Not covered:** the guard's own CODEOWNERS reader (`factory/snapshot.py`, `internal/snapshot`) keeps its rules.

## Open Questions

None.
