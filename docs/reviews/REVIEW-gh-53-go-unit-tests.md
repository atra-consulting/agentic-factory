# Code Review - gh-53-go-unit-tests

**Date**: 2026-12-24
**Branch**: gh-53-go-unit-tests
**Base**: main
**Files Reviewed**: 5
**Review Rounds**: 2

## Summary

Adds unit tests for `internal/pattern`, `internal/envrules` and `internal/approvers`. No production code changes. Round 1 found no wrong expectation and no secret. It found rules that a weakened program could break without a failing test. All are closed. A mutation run confirms it: 27 of 27 caught.

bpf-review has no fix agents here. The caller fixed the findings directly. Round 2 was one focused review of that fix commit.

## Review Rounds

### Round 1

**Issues found**: 16 (0 critical, 8 warning, 8 suggestion; duplicates merged) | **Fixes applied**: 16

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | WARNING | `internal/pattern/pattern_test.go` | Group repeat weight not pinned | parity, security | `(a{100}b){11}` | direct |
| 2 | WARNING | `internal/pattern/pattern_test.go` | No top-level bar after a closed group | parity, security | lookahead plus `(a)\|b` | direct |
| 3 | WARNING | `internal/pattern/pattern_test.go` | Leading `]` and `^` in a class not tested | parity (sonnet) | `[]**]`, `[^]a**]` | direct |
| 4 | WARNING | `internal/pattern/pattern_test.go` | Length limit tested only against `MaxLen` | parity, security | literals 1000 and 1001 | direct |
| 5 | WARNING | `internal/pattern/pattern_test.go` | `$` tested against newlines only | security (opus) | space and CR cases | direct |
| 6 | WARNING | `internal/envrules/envrules_test.go` | Prefix not pinned to the start | security (opus) | `LD_OPENSPEC_X` | direct |
| 7 | WARNING | `internal/envrules/envrules_test.go` | Name anchor not pinned against line breaks | security (opus) | two-line name | direct |
| 8 | WARNING | `internal/approvers/approvers_test.go` | Character sets only partly pinned | security (opus) | three cases and an ASCII loop | direct |
| 9 | SUGGESTION | `internal/pattern/pattern_test.go` | Hex letters and second digit | parity (sonnet) | `\x4A\x4a`, `\x4z` | direct |
| 10 | SUGGESTION | `internal/pattern/pattern_test.go` | Punctuation bounds | parity (sonnet) | `\~`, `\` plus control character | direct |
| 11 | SUGGESTION | `internal/pattern/pattern_test.go` | `a*?+` missing | parity (sonnet) | added | direct |
| 12 | SUGGESTION | `internal/envrules/envrules_test.go` | Secret suffix segments | parity (sonnet) | `OPENSPEC_TOKEN_A_B` | direct |
| 13 | SUGGESTION | `internal/envrules/envrules_test.go` | Comment above the wrong rows | parity (sonnet) | rows moved | direct |
| 14 | SUGGESTION | `internal/pattern/pattern_test.go` | `\k` never reached | parity (sonnet) | `(a)\k` | direct |
| 15 | SUGGESTION | `internal/pattern/pattern_test.go` | Syntax after a closed class | security (opus) | `[a]**` | direct |
| 16 | SUGGESTION | `internal/pattern/pattern_test.go` | Archive exclusion anchor | security (opus) | nested archive path | direct |

### Round 2

**Issues found**: 1 | **Fixes applied**: 1

| # | Severity | File | Issue | Found by | Fix | Fixed by |
|---|----------|------|-------|----------|-----|----------|
| 1 | SUGGESTION | `internal/envrules/envrules_test.go` | `OPENSPEC_TOKEN_A_B` accepted without a reason | security (sonnet) | comment added | direct |

## Remaining Issues

No remaining issues in the changed files.

Found outside this change, in production code. Both came out of the plan review. Fixing them changes a check, so they need an approved ADR first:

1. `internal/pattern/pattern.go` (`endOfText`): `(a$|b)\n` matches `"a\n"` in Python, not in Go.
2. `internal/pattern/pattern.go` (`Compile`): with ignore case, `İ` or `ı` in a class range changes the range or the text. `[ı-ʒ]` matches `z` in Go only. `^[Ā-ſ]$` matches `ı` in Python only.

## Project Context Validation

`CLAUDE.md` and `AGENTS.md`: standard library tests, no network, no new dependency, no ADR needed. No PRD (small task). The context summary dispatch was skipped: it only feeds fix planning, and there was none.

## Next Steps

- Decide on the two Go/Python differences.

---
Generated with Claude Code - bpf-review v1.10.0
