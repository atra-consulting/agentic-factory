# ADR-0055: `doctor` Reads CODEOWNERS as GitHub Does

- **Status:** Accepted
- **Date:** 2026-12-28
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 13.1 and 13.3
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-28; the two work limits, 2026-12-28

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
- **Work limit:** the check stops after 500,000,000 steps. The row fails with `{file}: more than 500000000 matching steps`. A pattern part that is walked over a path costs one step for each part of the path. Each turn of the `*` and `?` matcher costs one step.
- **`build_paths` in Python:** in `init` and `doctor`, all matching of `build_paths` patterns against repo paths shares a limit of 10 seconds. Then the program exits 1 with one message: `build_paths: matching takes more than 10 seconds`. The Go regex engine cannot backtrack and has no limit.

## Consequences

- A repo that passes today can fail. The row names at most 5 uncovered paths.
- `apps/` and `/src` now cover what they cover on GitHub.
- A very large CODEOWNERS file over many files fails the row, although GitHub may protect every path. Example: 1,000 wildcard rules over 20,000 files.
- **Not covered:** the scope check of `check` matches `build_paths` without a limit. The job timeout stops it.
- **Accepted:** Go has no limit on the number of `build_paths` patterns. A large config makes `init` and `doctor` slow: 20,001 patterns over 10,000 files take about 40 seconds.
- **Not covered:** whether an owner exists and has write access. That stays "cannot verify here".
- **Not covered:** the guard's own CODEOWNERS reader (`factory/snapshot.py`, `internal/snapshot`) keeps its rules.

## Open Questions

None.
