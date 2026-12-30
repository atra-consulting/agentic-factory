# Code Review - gh-6-runner-images

**Date**: 2026-12-29
**Branch**: gh-6-runner-images
**Base**: main
**Files Reviewed**: 23
**Review Rounds**: 2

## Summary

Review of the factory side of ADR-0060: the pinned proxy image, the registry pull in the job workflow, the new image workflow, `doctor`, tests and docs. Implementation was staged, not committed, at review time. No critical issue. 4 warnings, 6 suggestions. No path found for the registry token into a container, an argument list or a later step.

## Review Rounds

### Round 1

**Issues found**: 10 | **Fixes applied**: 10

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `internal/doctor/doctor.go:42` | `doctor` requires no code owner for `.github/images/`. An ownerless CODEOWNERS line lets a recipe change merge without review, and the merge pushes the image. | security-reviewer (opus) | Committed `.github/images/` paths need an owner | orchestrator |
| 2 | WARNING | `internal/shipped/files/workflows/factory-images.yml:39` | `factory_commit` accepts any 40 hex digits. GitHub can serve a fork's commit through the parent repo. The reviewer steps do not compare it with `main`. | security-reviewer (opus) | The build takes the recipe only from a commit on `main`; the reviewer runs "Pin a Release" | orchestrator |
| 3 | WARNING | `internal/workflow/workflow_test.go` | Two regressions pass the tests: the proxy digest differs between `docker pull` and `docker run`; the test image is not pulled and the Docker config is mounted into the container. | security-reviewer (opus) | Each container must run a pulled image and gets no login; both mutations now fail | orchestrator |
| 4 | WARNING | `internal/shipped/files/workflows/factory-images.yml` (push job) | A package first pushed from a public repo may come out public, with Claude Code in it. A public package cannot become private again. GitHub's docs contradict each other (checked 2026-12-29). | security-reviewer (opus) | The workflow refuses a public repo (completed in round 2) | orchestrator |
| 5 | SUGGESTION | `internal/shipped/files/workflows/factory-images.yml:103` | The host reads `test.log`, which the test container controls. A symlink prints another file; a FIFO hangs the step. | security-reviewer (opus) | Only a real file is printed, never a link | orchestrator |
| 6 | SUGGESTION | `internal/shipped/files/workflows/factory-images.yml` (`box`) | The harness check uses `--pids-limit 2048`; the agent job uses 512. | security-reviewer (opus) | 512 for the harness | orchestrator |
| 7 | SUGGESTION | `internal/shipped/files/workflows/factory-images.yml` (check job) | The trial differs from a real run in path and user. The comment says "as a run sees it". The contract does not forbid a dependence on the checkout path. | security-reviewer (opus) | Comment corrected; contract forbids a dependence on the checkout path | orchestrator |
| 8 | SUGGESTION | `internal/shipped/files/workflows/factory-images.yml` (push job) | A rebuild of the same commit moves the tag. The pinned digest is then untagged, and a cleanup can delete it. | security-reviewer (opus) | The tag holds the run ID and attempt | orchestrator |
| 9 | SUGGESTION | `internal/shipped/files/workflows/factory-images.yml` (`pinned=`) | `grep -m1` in a pipe under `pipefail` can fail the step after the push. | security-reviewer (opus) | Output read into a variable first | orchestrator |
| 10 | SUGGESTION | `docs/setup/github.md` | Both images go up as one artifact. Private repos have a storage quota. The docs do not say so. | security-reviewer (opus) | Quota named in the setup guide | orchestrator |

### Round 2

**Issues found**: 3 | **Fixes applied**: 3

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `internal/shipped/files/workflows/factory-images.yml` (build job) | A public repo still uploaded the harness, with Claude Code, as a workflow artifact before the push job refused. | security-reviewer (sonnet) | The first build step refuses a public repo | orchestrator |
| 2 | WARNING | `docs/adr/0060-the-factory-pins-the-proxy-image.md` | Two rules were added after the approval. Both only tighten it. A person must confirm the text. | security-reviewer (sonnet) | The owner approved both additions, 2026-12-29 | orchestrator |
| 3 | SUGGESTION | `internal/doctor/doctor.go` | No owner was required for the test recipe before it existed. | security-reviewer (sonnet) | Required once the image workflow is committed | orchestrator |

### Post-Review Check

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | SUGGESTION | `internal/shipped/files/workflows/factory-images.yml` | A re-run carries the event of the first run, so a repo made public later still read as private. | security-reviewer (sonnet) | Both steps ask GitHub for the current value and stop without an answer | orchestrator |

## Remaining Issues

No remaining issues.

## Project Context Validation

No PRD. ADR-0060 is approved by the owner and recorded in commit `bdff2f7`. `scripts/check.sh` and the build passed before the review.

Not verified: anything on a real GitHub runner, `ghcr.io` package linking and access, artifact size, the pinned action SHAs against their version comments, the lockfile hashes against the npm registry. Both pinned image digests were checked after the review: each is a multi-platform index with `linux/amd64`.

## Next Steps

- Ensure all tests pass
- Update documentation if needed
- Create PR when ready

---
Generated with Claude Code - bpf-review v1.10.0
