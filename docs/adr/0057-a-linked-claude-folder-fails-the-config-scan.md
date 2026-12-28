# ADR-0057: A Linked `.claude` Folder Fails the Config Scan

- **Status:** Proposed
- **Date:** 2026-12-28
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 9.3 and 12.8
- **First slice:** yes
- **Changes:** [ADR-0016](0016-protected-paths-forbidden-flags-and-config-scan.md): the scan also fails a link or submodule named `.claude`.
- **Approved by:** Karsten Silz, 2026-12-28

## Context

The scan reads `.claude/settings.json` files. A committed link `.claude` or `.Claude` hides them: its target can set `bypassPermissions`, and neither `check` nor the assessment sees it (GH-99).

## Decision

We fail what we cannot look into.

- A name counts as `.claude` when it becomes `.claude` after removing the characters that HFS+ ignores, then NFKC and full case folding (as in ADR-0053).
- Such an entry, at any depth, that is a symlink (mode 120000) fails the `harness_config_scan` row of `check` and is an assessment blocker.
- A submodule (mode 160000) of that name is an assessment blocker. `check` cannot see it: in the export it is an empty folder.

## Consequences

- A project that links `.claude` must commit a real folder. Until then, no run passes `check`.
- **Accepted:** `init` still follows links at `.git/HEAD`, `.git/config` and `.git/objects`. `git clone` creates none.

## Open Questions

None.
