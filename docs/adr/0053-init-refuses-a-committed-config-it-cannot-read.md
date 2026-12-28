# ADR-0053: `init` Refuses a Committed Config It Cannot Read

- **Status:** Accepted
- **Date:** 2026-12-28
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 13.5 and 13.7
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-28

## Context

`init` only completes and tightens an existing config (13.7). It reads the committed config as "no config" when the file is over 1 MB or not UTF-8. It then writes a skeleton, and `protected_paths` is gone. A path that differs only by letter case, such as `.Factory/config.json`, does the same on macOS. A second `protected_paths` key can empty the list (GH-99).

## Decision

We stop `init` when the commit has a config that it cannot read safely.

- `init`, `init --scan` and `init --apply` exit 4 before any question and before any write when the commit has one of these:
  - `.factory` as anything but a folder,
  - `.factory/config.json` as anything but a regular file of at most 1,000,000 bytes of UTF-8,
  - a path that is not exactly `.factory` or `.factory/config.json`, but becomes one of them after removing the characters that HFS+ ignores (ADR-0045), then NFKC and full Unicode case folding. macOS opens `conﬁg.json` as `config.json`.
- `init` and `doctor` read the committed config with the strict JSON reader. Everything that it refuses, such as a duplicate key, `NaN` or a lone surrogate, is reported as `not JSON`.
- `doctor` reports the reason in its `config` row.

## Consequences

- No committed `protected_paths` can be lost without a message.
- A linked config now exits 4 before the questions. It exited 2 after them.
- A person repairs the file by hand, then reruns `init`.
- **Not covered:** a config that is not committed. The diff shows what `init` replaces.

## Open Questions

None.
