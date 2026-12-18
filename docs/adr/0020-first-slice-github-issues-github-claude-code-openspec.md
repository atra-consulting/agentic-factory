# ADR-0020: First Slice Is GitHub Issues, GitHub, Claude Code and OpenSpec

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/01-front.md`, sections 4.4, 4.3 and 2 (Almanach repo)
- **First slice:** yes

## Context

No part of the design has run end to end. The brief names a large core set. Building all of it first would hide errors. GitHub Issues with GitHub is the only tracker-host pair where every trigger event has a record, including dispatch by `GITHUB_TOKEN` [S-7492]. The design calls the cut a proposal.

## Decision

We build one vertical slice first. It is cloud only: GitHub Issues, GitHub, Claude Code and OpenSpec. The core set stays as the brief sets it.

**In the slice:** Gates 1 to 5. Phases intent (a complete intent in the ticket is copied), spec, plan and build. `init`, `doctor`, `config show` and `config validate`. Fixed `[auto]` definition-of-done lines. Approvers as `users:` lists.

**Later:** local mode and promotion, refine, `--no-ticket`, `config set` and the framework installer, `[review]` lines, drafted intent, the test phase, tags and attachments, `group:` approvers, `four_eyes: false`, revise-build from a PR comment, crash recovery by `attempt`, `debug.trace`.

**Core set, not in the slice:** Jira Cloud, YouTrack, Bitbucket Cloud, GitLab, Codex, Copilot CLI, Claude Desktop, Spec Kit, BMad. Each has an `ext-` file in the design.

**Build order:**

1. Config schema, markers, file schemas, CLI skeleton, exit codes.
2. GitHub tracker and host adapters, with recorded fixtures.
3. The guard as a pure function, tested against every row of 7.6.
4. `fetch`.
5. Harness adapter and the OpenSpec block.
6. `check`.
7. `publish`, with apply and PR.
8. The test job and the failure job.
9. The workflow and its environments.
10. `init` and `doctor`. Until `init` exists, write the `init` block by hand.

**Spikes before step 5:** the OpenSpec prompt per phase (OQ 2); whether `--bare` loads framework commands (OQ 23); who may move a ticket on GitHub (OQ 36); egress and runner type (OQ 25, OQ 64).

**The slice is done when:** `init` completes, all mode-A attack tests pass, manual tests 1, 21 and 24 pass, install time is measured, one ticket runs through all five gates, `doctor` passes, and cost per run is recorded. The slice is not go-live.

## Consequences

- Fast evidence on one path. Bitbucket and GitLab stay core in name only until attack test 21b passes.
- The slice skips local mode. Local mode, optional tickets and Claude Desktop wait (ADR-0025, ADR-0026).
- The design's done list names manual test 24 "because the slice includes local interviews". The cut here is cloud only. The design contradicts itself. A person must settle it.
- Gaps to close before building: OQ 59 to OQ 63.

## Open Questions

- OQ 2, OQ 23, OQ 25, OQ 36, OQ 64: the spikes above.
- OQ 59 to OQ 63: section parser, definition-of-done grammar, guard function, patch from base export, GitHub identities.
