# Code Review - gh-42-go-release-switch-over

**Date**: 2026-12-29
**Branch**: gh-42-go-release-switch-over
**Base**: main
**Files Reviewed**: 273
**Review Rounds**: 2

## Summary

The branch releases the Go program from CI, switches the workflow template to it, rewrites the outside-in tests in Go and removes Python.
Round 1 covers the whole branch: no CRITICAL, 3 WARNING, 5 SUGGESTION, all fixed in 11db5fe.
Round 2 covers that commit: no CRITICAL, 1 WARNING, 3 SUGGESTION, all fixed. No exploitable break in the shipped code. The one loss against `main`: finding 1.

Checked without a finding: `scripts/check.sh` exits 0; the release build gives equal bytes twice; 23,794 frozen requests give the same answers on `main`'s Python; `release.yml` matches ADR-0059 (by reading); in every template job the hash check comes before the first run.

Not tested: the release workflow on GitHub, the pin commands against a real release, the containers, Linux.

## Review Rounds

### Round 1

**Issues found**: 8 | **Fixes applied**: 8

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `tests/blackbox/guard_test.go:498` | No Go test holds the rule that a team approval binds to the account ID. With `&a.id` in `internal/snapshot/snapshot.go:101` set to `nil`, all Go tests pass; the Python test failed. The test map names a twin that does not check it. | security-reviewer (opus) | Test: a renamed login gets no role | orchestrator |
| 2 | WARNING | `internal/publish/publish.go:462` | No test holds the re-check right before the push. Without `checkAgain()`, the tests pass. Old gap: Python seems not to have covered it either (not verified). | security-reviewer (opus) | Test: the ticket changes before the push | orchestrator |
| 3 | WARNING | `internal/snapshot/snapshot.go:105` | Mostly no test builds a snapshot from tracker data: `Edited` (308), `BodyEditedAt` (249), `CannotTell` (105) and bot accounts (267) can change unnoticed. Code is correct today. | security-reviewer (opus) | Tests for edited markers, edited body, unreadable team, bot account | orchestrator |
| 4 | SUGGESTION | `internal/gitrepo/gitrepo_test.go:166` | `TestProgramMustBeOnAnAbsolutePath` cannot fail. It passes without the `filepath.IsAbs` check; the same check in `internal/export/git.go:22` has no test either. | security-reviewer (opus) | Both tests run in a folder that holds `git` | orchestrator |
| 5 | SUGGESTION | `docs/setup/github.md:22` | The pin commands verify `refs/pin/tag`, but the render step says to use a checkout at the release tag. A stale local tag wins. Add `git checkout --detach refs/pin/tag`. | security-reviewer (opus) | Render step checks out the verified commit | orchestrator |
| 6 | SUGGESTION | `docs/setup/github.md:52` | A failing `go run` leaves an empty `factory.yml`, and the pipe exits 0. Run it under `set -euo pipefail`. | security-reviewer (opus) | Render writes a new file, then moves it | orchestrator |
| 7 | SUGGESTION | `docs/setup/github.md:81` | A literal `\n- ` swallows two security instructions (lines 81 and 84). Already on `main`. | security-reviewer (opus) | Real line breaks | orchestrator |
| 8 | SUGGESTION | `cmd/probe-youtrack/main.go:4` | Before the repo goes public: a real YouTrack host here and in `docs/setup/youtrack.md`; 29 tracked files with an email address or home path; `docs/factory/05-sources.md:93-95` names internal projects. Also test-map rows 589-603 name no Go test. | security-reviewer (opus) | Example host; internal source list removed; test-map rows filled. Emails and home paths stay | orchestrator |

### Round 2

**Scope**: commit 11db5fe. **Issues found**: 4 | **Fixes applied**: 4

Each new test fails when its protection is removed.

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | this file, the review state | Both quote the real YouTrack host. Committing them puts it back. | security-reviewer (sonnet) | Removed | orchestrator |
| 2 | SUGGESTION | `docs/factory/00-index.md:85` | Points to paths that are gone. | security-reviewer (sonnet) | Sentence removed | orchestrator |
| 3 | SUGGESTION | `tests/blackbox/fakes_test.go:186` | Maps change after the unlock. | security-reviewer (sonnet) | Change moved inside the lock | orchestrator |
| 4 | SUGGESTION | `docs/setup/github.md:40` | The checkout sits outside the fail-closed block. | security-reviewer (sonnet) | Moved into the block | orchestrator |

## Remaining Issues

- **SUGGESTION** `internal/workflow/workflow.go:147`: `Render` ignores an extra key in `values` (found by the post-review test). A misspelled required key still fails. The deleted Python did the same, so a change would alter a recorded contract. Not changed here.

For the owner, before the repo goes public: email addresses and home paths stay in tracked files, and Git history keeps removed text.

## Project Context Validation

- No change lacks an ADR. ADR-0059 covers the release, the template switch, the tests, the Python removal and the `run` job.
- The reviewer cannot verify an approval from the branch alone. Both approvals of ADR-0059 came from the owner's answers during this work. Confirm them in the pull request.
- The `run` job's code came before its approval (a31584b before e62cf00).
- PRD requirement 7, "No test coverage is lost": finding 1 of round 1 closes the one gap found.

## Next Steps

- Run `scripts/check.sh`, then open the pull request.
- Owner: confirm both approvals of ADR-0059 in the pull request.
- Owner: decide on email addresses and home paths before the repo goes public.

---
Generated with Claude Code - bpf-review v1.10.0
