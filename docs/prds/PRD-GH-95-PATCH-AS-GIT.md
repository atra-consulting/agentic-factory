# PRD: Patch Checks Read a Patch as Git Does (GH-95)

## Business Summary
The factory checks every change the coding agent proposes. In four places the check and Git read a change differently. A crafted change could slip through. This work closes those places.

## Technical Summary
Build ADR-0049 in Python and Go: refuse control characters in patch paths, refuse impossible modes, require a changed file for a build, and compare the publish commit with the parsed patch before the push.

## Source
GitHub issue #95. ADR-0049, approved by Karsten Silz on 2026-12-26. Found in the security review of #40.

## Problem Statement
The patch is agent output, so it is untrusted.
- A TAB or CR in a path: the checks see one file, `git apply` changes another.
- An added file with `old mode 100755` / `new mode 100755` becomes executable.
- A modified file can claim the same pair and gains the executable bit (found while probing; covered by the publish comparison).
- An empty build patch passes, skips tests, and gets a success status.

## Business Requirements
- A crafted change cannot pass the path rules or add an executable file.
- A status never says tests passed when no test ran.
- Both programs behave the same.

## Implementation Approach
- Patch parser: a path with a control character (Unicode `Cc`) is a parse error.
- Check: an added file has no old mode; a deleted file has no new mode (`patch_validation`).
- Check: a `build` result needs a non-empty patch (`build_scope`).
- Publish: after the commit and before the push, read paths, change kind and both modes of the commit. Any difference to the parsed patch exits 3.
- The intent run writes its own patch and already verifies its one file. It stays as is.

## Test Strategy
Outside-in tests in `tests/blackbox/`, Python first, then Go. Regenerate expected verdicts from Python and read the diff.

## Non-Functional Requirements
Standard library only. No new dependency. No new exit code or check name. Fail closed.

## Success Criteria
- `scripts/check.sh` passes.
- Each case in the issue fails on both programs; nothing is pushed.
- ADR-0049 is `Accepted`; notes updated.

## Technical Requirements
Same output, exit codes and hashes in `factory/` and `internal/`. Git runs as today: no system, global or repo config.
