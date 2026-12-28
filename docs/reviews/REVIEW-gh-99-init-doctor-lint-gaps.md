# Code Review - gh-99-init-doctor-lint-gaps

**Date**: 2026-12-28
**Branch**: gh-99-init-doctor-lint-gaps
**Base**: main
**Files Reviewed**: 56
**Review Rounds**: 3

## Summary

Branch closes six gaps in `init`, `doctor`, the assessment, the config scan, the repo listing and `config` output, in Python and Go.

- Three rounds (the second on the fix commit `5d136a7`, the third on `b068cb3`). Reviewers `security-reviewer` (opus) and `parity-reviewer` (opus). No fix agents in this project.
- No critical finding. No repo found that gets a wrong pass, forges output or hides a config.
- No difference in verdict, hash or stdout between Python and Go for healthy or odd input in the changed areas, apart from findings 3 and 8.
- Warnings: two slow or hanging `doctor` runs on crafted repos, one `check` crash, one older slow lint.
- Findings come from the reviewers' own runs. The orchestrator did not rerun them.

## Review Rounds

### Round 1

**Issues found**: 8 | **Fixes applied**: 7 (after the review, on the user's decision)

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `factory/doctor.py:77`, `:111`, `:140`; `internal/doctor/doctor.go:103`, `:156`, `:223` | New. CODEOWNERS matcher has no work limit. 199,000 rules and 1,000 links: Python 125 s, Go 7.6 s (`main`: 0.9 s). One rule with 100,000 characters and one long name: Python not done after 60 s. ADR-0055 sets no limit | security-reviewer (opus) | Work limit of 500,000,000 steps (ADR-0055, approved after the review) | orchestrator (direct) |
| 2 | WARNING | `factory/doctor.py:136` | New. `doctor` runs `build_paths` regexes over every committed path. `^(a+)+$` and one 41-character name: Python not done after 40 s. Go 0.4 s (RE2). A weaker form exists on `main` (`factory/assess.py:158`, read, not run) | security-reviewer (opus) | 10-second limit on `build_paths` matching in Python `init` and `doctor` (ADR-0055) | orchestrator (direct) |
| 3 | WARNING | `factory/check.py:486`; `internal/check/check.go:706` | New. A linked `.claude` below a folder whose name is not UTF-8: the raw name goes into the failure detail, `out/verdict.json` cannot hold it. Exit 1, no verdict, not exit 3 (both programs; macOS run with an empty patch). Fails closed | parity-reviewer (opus) | Failure detail that `verdict.json` cannot hold is escaped | orchestrator (direct) |
| 4 | WARNING | `factory/workflow.py:166` | On `main`. Lint is quadratic on blank lines, Python only (`^\s+environment:`). 60,000 blank lines: 4 s. About 15 minutes at 1 MB (extrapolated) | security-reviewer (opus) | Indent pattern no longer crosses lines | orchestrator (direct) |
| 5 | SUGGESTION | `factory/repoblob.py:143`; `internal/repoblob/repoblob.go:320` | New claim. ADR-0058 says memory stays bounded. The limits cover `git` output only. One tree with 12,000,000 entries: `git` child used 444 MB. Programs still stop with exit 1 | security-reviewer (opus) | ADR-0058 sentence corrected | orchestrator (direct) |
| 6 | SUGGESTION | `internal/doctor/doctor.go:273`; `factory/doctor.py` | On `main`. Committed config that is valid JSON but no object (`[]`, `5`, `"init"`, `false`): `doctor` crashes, exit 1, no rows | parity-reviewer (opus) | `config` row `not a JSON object`; wrongly typed sections are skipped by the assessment | orchestrator (direct) |
| 7 | SUGGESTION | `factory/doctor.py:152`; `internal/doctor/doctor.go:248` | On `main`. Committed config `null`: no `config` row. `doctor` still exits 3 | security-reviewer (opus), parity-reviewer (opus) | `config` row `not a JSON object` | orchestrator (direct) |
| 8 | SUGGESTION | tar unpacking used by `check` | `base.tar` with `.claude` twice and a non-empty patch: Go refuses the tar and writes no `verdict.json`, Python writes one. Both exit 3. Not run on `main`; not in the notes | parity-reviewer (opus) | Accepted; recorded in the notes | — |

### Round 2

Scope: commit `5d136a7` only.

**Issues found**: 5 | **Fixes applied**: 4

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 9 | CRITICAL | `factory/repoblob.py:144` | Added by the first fix. Python `doctor` searched raw paths instead of the NFKC form: a file such as `Ｓrc/x.py` under `build_paths` needed no owner. Go was right | security-reviewer (opus), parity-reviewer (opus), background security check | Python `doctor` matches the NFKC form again; test with a fullwidth path | orchestrator (direct) |
| 10 | WARNING | `internal/doctor/doctor.go:138` | The step limit did not count work in the length of a pattern. One 900,000-character line: 27.5 s in Go, row ok | security-reviewer (opus), background security check | `**` and wildcard tests do no work in the pattern's length (0.6 s) | orchestrator (direct) |
| 11 | WARNING | `internal/export/files.go:41` | `check` listed link rows in byte order, Python in name order. Older sort, visible since the first fix | parity-reviewer (opus) | Go sorts as Python does | orchestrator (direct) |
| 12 | SUGGESTION | `factory/config.py:303`; `internal/config/validate.go:394` | On `main`. `comment_authors: 5` with a YouTrack tracker crashed both programs | security-reviewer (opus), parity-reviewer (opus) | A number or bool counts as empty here; the type check reports it | orchestrator (direct) |
| 13 | SUGGESTION | `internal/doctor/doctor.go` | Go has no limit on `build_paths` matching: 20,001 patterns and 10,000 links took 42.8 s. ADR-0055 says Go needs no limit because it cannot backtrack | security-reviewer (opus) | — | — |

### Round 3

Scope: commit `b068cb3` only. `security-reviewer`: no findings.

**Issues found**: 1 | **Fixes applied**: 0

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 14 | WARNING | `internal/pattern/pattern.go:361`, `:393` | Older, not from `b068cb3`. Go matches an invalid byte in a path as U+FFFD, Python as U+DCxx. A `build_paths` pattern that names U+FFFD can make a CODEOWNERS row differ | parity-reviewer (opus) | Accepted by the user; recorded in the notes | — |

## Remaining Issues

- 8: accepted. Recorded in `docs/notes/go-port-choices.md`.
- 13: accepted by the user. Recorded in ADR-0055 and the notes.
- 14: accepted by the user. Recorded in the notes.
- `check` still matches `build_paths` without a time limit. The job timeout stops it (ADR-0055).
- Correction: the orchestrator first reported that the question prompts of `init` show committed values unescaped. That was wrong. The prompts show only detected defaults, which are fixed strings or restricted by a pattern. A committed config with terminal escape codes gave no control character in output or prompts. No change.
- Not tested by the reviewers: real GitHub behavior (for example, whether `* @o#x` counts as owned), Linux, Python 3.12, `publish` and `guard` end to end, the 60-second listing limit in a security run.

## Project Context Validation

- PRD: all six gaps have their fix or recorded acceptance. The reviewers found nothing that an ADR forbids.
- CLAUDE.md and AGENTS.md: ADR commit comes before every implementation commit. ADR-0016 has its `Changed by` line.
- `Approved by` in ADR-0053 to ADR-0058: the approval was given in the run that built the branch. The repo alone cannot prove it.

## Next Steps

- Run `scripts/check.sh`.
- Review the fix commit.
- Set ADR-0053 to ADR-0058 to `Accepted`.
- Create the pull request. Do not merge without a read.

---
Generated with Claude Code - bpf-review v1.10.0
