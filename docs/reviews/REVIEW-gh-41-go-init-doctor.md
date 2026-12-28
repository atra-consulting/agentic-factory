# Code Review - gh-41-go-init-doctor

**Date**: 2026-12-28
**Branch**: gh-41-go-init-doctor
**Base**: main
**Files Reviewed**: 49 outside `docs/`
**Review Rounds**: 2

## Summary

The branch ports `init`, `doctor`, the assessment, the repo reader and the workflow files to Go. Two reviewers found no critical issue. The parity review found differences on unusual input. The security review found one warning in a developer script. No trust rule can be broken through `init`, `doctor` or the repo reader, as far as they tested. Neither asks for a new ADR.

## Review Rounds

### Round 1

**Issues found**: 16 | **Fixes applied**: 6 (9 recorded as accepted differences)

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `internal/cli/setup.go` | A typed answer that is not UTF-8 becomes U+FFFD and is written to the config. Python exits 1 | parity-reviewer (opus) | A line that is not UTF-8 ends the run | orchestrator |
| 2 | WARNING | `internal/assess/assess.go` | `doctor` crashes on a committed `build_paths` regex that only Python reads | parity-reviewer (opus) | Lookaround patterns are skipped and reported | orchestrator |
| 3 | WARNING | `internal/repoblob/repoblob.go` | A `TMPDIR` that does not exist fails in Go; Python falls back | parity-reviewer (opus) | Listed as a difference | orchestrator |
| 4 | WARNING | `internal/doctor/doctor.go` | A lone surrogate in a config key is printed; Python crashes | parity-reviewer (opus) | `doctor` stops with exit 1 | orchestrator |
| 5 | WARNING | `internal/strictjson/strictjson.go` | Go reads deeper JSON than Python | parity-reviewer (opus) | Listed as a difference | orchestrator |
| 6 | WARNING | `internal/cli/args.go` | `--` after a command passes in Go; Python 3.13 refuses it | parity-reviewer (opus) | Listed as a difference | orchestrator |
| 7 | WARNING | `scripts/export_shipped.py` | With a linked `internal/shipped/files`, the script deletes files outside the repo | security-reviewer (opus) | The script refuses links (completed in round 2) | orchestrator |
| 8 | SUGGESTION | `internal/pycompat/text.go` | Final sigma after U+02B0 or U+037A differs | parity-reviewer (opus) | Listed as a difference | orchestrator |
| 9 | SUGGESTION | `internal/initcmd/initcmd.go` | The UTF-8 check runs before the link check, so the exit code differs | parity-reviewer (opus) | Link checks run first | orchestrator |
| 10 | SUGGESTION | `internal/strictjson/strictjson.go` | `Infinity` in a hand-made draft is read as `NaN` | parity-reviewer (opus) | Listed as a difference | orchestrator |
| 11 | SUGGESTION | `internal/initcmd/initcmd.go`, `internal/doctor/doctor.go` | Output errors are ignored; `init` can exit 0 with its output lost | both (opus) | Write errors are returned | orchestrator |
| 12 | SUGGESTION | `internal/cli/args.go` | A value that starts with `-` and holds a space is read as an option | parity-reviewer (opus) | Listed as a difference | orchestrator |
| 13 | SUGGESTION | `internal/cli/args.go` | `init -hx` exits 1; Python prints help | parity-reviewer (opus) | Listed as a difference | orchestrator |
| 14 | SUGGESTION | `internal/repoblob/repoblob.go` | Ctrl-C at a question leaves the temporary Git folder | security-reviewer (opus) | Listed as a difference | orchestrator |
| 15 | SUGGESTION | `internal/repoblob/repoblob.go` | Not verified: unbounded `ls-tree` output; a fatal Go error exits 2 | security-reviewer (opus) | — | — |
| 16 | SUGGESTION | `internal/cli/args.go`, `internal/cli/setup.go` | `init <&-` exits 4 in Go and 1 in Python | parity-reviewer (opus) | Listed as a difference | orchestrator |

### Round 2

Re-review of the fixes from round 1.

**Issues found**: 7 | **Fixes applied**: 6

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `scripts/export_shipped.py` | The link check misses a linked `shipped.json` and a linked parent folder | security-reviewer (sonnet) | Every read, write and delete path must resolve to itself | orchestrator |
| 2 | WARNING | `internal/assess/assess.go` | The round 1 fix gives exit 3 for `src/**`; Python exits 1 | parity-reviewer (sonnet) | Skip only patterns that lookarounds alone stop | orchestrator |
| 3 | WARNING | `internal/initcmd/initcmd.go` | A lost output line leaves `init --apply` half done | both (sonnet) | Write every file, then report the error; ignore SIGPIPE | orchestrator |
| 4 | WARNING | `internal/doctor/doctor.go` | The rows before a lone surrogate are dropped | parity-reviewer (sonnet) | Print them, then exit 1 | orchestrator |
| 5 | SUGGESTION | `scripts/export_shipped.py` | The script reads shipped sources through links | security-reviewer (sonnet) | Same resolve check on the sources | orchestrator |
| 6 | SUGGESTION | `docs/notes/go-port-choices.md` | An over-long `build_paths` regex is not covered by the note | parity-reviewer (sonnet) | Note corrected | orchestrator |
| 7 | SUGGESTION | `internal/initcmd/initcmd.go` | Before a UTF-8 or link refusal, Python prints the report and Go does not | parity-reviewer (sonnet) | — | — |

## Post-Review Check

End-to-end run of `init --scan`, `init`, `init --apply` and `doctor` on both programs, with drafts crossed between them: byte-identical on the normal flow. Four edge differences:

| Severity | File | Issue | Fix |
|----------|------|-------|-----|
| WARNING | `internal/cli/setup.go` | With a closed pipe, `doctor` and `init` die of SIGPIPE | Ignore SIGPIPE for both commands |
| WARNING | `internal/assess/assess.go` | A lookaround that Python also refuses gives exit 3, not 1 | Noted as a difference |
| WARNING | `internal/pattern/pattern.go` | A lone surrogate in a regex value: Go refuses, Python does not | Noted as a difference |
| SUGGESTION | `internal/assess/assess.go` | With a lookaround and a symlink, Go refuses a Python draft | Noted as a difference |

## Remaining Issues

- Round 2, finding 7: cosmetic. Exit codes and written files match.
- Round 1, finding 15: not verified. A cap on `ls-tree` output belongs in both programs.
- The other accepted differences are listed in `docs/notes/go-port-choices.md`.
- Gaps that both programs share are listed there too. A fix changes behavior and needs an ADR.

## Project Context Validation

The diff changes nothing under `factory/`, adds no dependency and changes no CI workflow. It follows ADR-0035.

## Next Steps

- Run the post-review check.
- Create the pull request.

---
Generated with Claude Code - bpf-review v1.10.0
