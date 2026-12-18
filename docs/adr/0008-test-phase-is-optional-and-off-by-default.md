# ADR-0008: The Test Phase Is Optional and Off by Default

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 7.1 (test phase and test retry); `docs/factory/03-reference.md`, sections 7.6, 8.6 and 11.4 (Almanach repo)
- **First slice:** later (4.4 lists the test phase as later). The test job that runs `test_command` after build is in the slice.

## Context

Build already runs checks and the project's tests. A separate test phase adds tests for each acceptance criterion and a `test.md` that maps them. It costs another agent run. Not every project wants that. A test run must also not become a place where an agent learns from failing tests and tunes them.

## Decision

We offer an optional test phase after build. It is off unless `phases.test.enabled` is `true`. The default is `false` (8.6).

- **Deliverable:** `test.md`, plus tests for each `BAC` and `AC` (ADR-0007). It sits in the pull request.
- **Approval:** none. Reviewers read it in the pull request (Gate 5).
- **Choice:** the test phase asks no questions (8.1, 8.6). No eagerness level applies.
- **Choice:** a test run may add `test.md` and files under `build_paths`. It changes no spec or plan, except task check-offs (12.8).
- **Choice: test retry.** The test job runs the tests at most twice, for flake tolerance. The agent gets no feedback. The test log never enters `in/` (7.1).
- If tests fail twice, the failure job posts a `stop` marker with `reason=test_failed` and moves the ticket to `build_failed` (7.6). Exit code 6.
- A `[Human]` comment resumes a ticket in `build_failed`.
- **Choice, states:** with the phase off, a passing build goes to code review and publish opens the PR. With the phase on, it goes to the `test` state, and the test run opens the PR (7.6, `build` marker field `pr`).
- The `test` state exists in `tracker.states` only when the phase is on (8.6).

## Consequences

- Projects pay for the test phase only when they turn it on.
- The agent never sees test output. This limits tuning to the test, but it also gives the agent no hint on why a test failed. The retry is only for flaky tests.
- A builder must keep the test job and the test phase apart. The job runs in `build` and `test`. The phase is the `test.md` run.
- With `test.md` present, the pull request check "tests self-reported" still holds: the factory status says "factory checks passed; tests self-reported" (7.4).
- `doctor` and `init` must handle a config where the phase is off and the `test` state is unmapped.

## Open Questions

None for this decision. Related: `OQ 56` (how `test.md` maps onto each framework's files).
