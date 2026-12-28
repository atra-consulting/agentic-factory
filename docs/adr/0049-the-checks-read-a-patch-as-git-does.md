# ADR-0049: The Checks Read a Patch as Git Does

- **Status:** Accepted
- **Date:** 2026-12-26
- **Design source:** `docs/factory/00-index.md`, section 12.8
- **First slice:** yes
- **Changed by:** ADR-0050: adds parser rules.
- **Approved by:** Karsten Silz, 2026-12-26

## Context

A security review of the Go port (#40) found three places where the checks and Git disagree about a patch. All three are reproduced. Python and Go behave the same, so the port did not cause them. The patch is agent output, so it is untrusted.

1. **TAB or CR in a path.** The checks read `package.json<TAB>.ok`. `git apply` changes `package.json`. A rule that is anchored at the end of a path does not match, so a patch can change a protected or harness file.
2. **Executable bit on a new file.** An added file with the header lines `old mode 100755` and `new mode 100755` passes the check. Git creates an executable file.
3. **Empty build patch.** A `build` result with an empty patch passes the checks. `run-tests` skips the tests. `publish` pushes an empty commit and sets the success status.

## Decision

We make the checks refuse what they cannot read the way Git does. Both programs change together.

- A patch path holds no control character. TAB, CR and LF count.
- An added file has no old mode. A deleted file has no new mode.
- A `build` result needs a patch that changes at least one file.
- `publish` compares the paths and modes of its commit with the parsed patch before it pushes. A difference fails the check.

## Consequences

A crafted patch can no longer pass the path rules or add an executable file. A status never says that tests passed when no test ran. A build that has nothing to change now stops the ticket. A builder must add outside-in tests for each case on both programs.

Until then, a person must read the file list and file modes of each factory pull request before a merge.

## Open Questions

None.
