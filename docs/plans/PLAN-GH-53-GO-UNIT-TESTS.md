# Implementation Plan: GH-53-GO-UNIT-TESTS

## Business Summary
Three safety rule packages have no unit tests of their own. This plan adds them. A wrong change to these rules then fails fast.

## Technical Summary
Add table tests for `internal/pattern`, `internal/envrules` and `internal/approvers`. Carry over the Python cases and add fail-closed inputs. Test files only; no production code changes. Main risk: a test that locks in a Go behavior that differs from the Python reference, so expected values get checked against Python.

## Test Command
`scripts/check.sh`

## Current Coverage (checked 2026-12-24)
`go test -cover ./...`: 0% for all three. Outside-in tests on a `go build -cover` binary:

| Package | Statements | Not reached |
|---|---|---|
| `internal/pattern` | 92.2% | several rejection branches in `class`, `scan`, `Compile` |
| `internal/approvers` | 85.7% | non-string value, duplicate user |
| `internal/envrules` | 40.0% | most of `Framework` and `Forbidden` |

## Tasks
### 1. Unit Tests
**Agent:** direct
**Model:** n/a

- [ ] `internal/pattern/pattern_test.go`: every form ADR-0038 rejects, with its reason; accepted forms; shipped patterns; `Compile` (length limit, compile error, groups, ignore case, dotless i, `$` before a last newline, archive lookahead); `MatchesAny` (NFKC); `IsSafeRelative`
- [ ] `internal/envrules/envrules_test.go`: allowed and rejected names per framework, secret-like names, unknown framework, core names, unset-only rule
- [ ] `internal/approvers/approvers_test.go`: both forms, non-strings, duplicates, spaces, empty parts, trailing newline, non-ASCII

### 2. Verification
**Agent:** direct
**Model:** n/a

- [ ] Compare expected reasons and results with `factory/regexsubset.py`, `factory/envcheck.py`, `factory/approvers.py`
- [ ] `go test -cover ./...` shows tests for all three packages
- [ ] `scripts/check.sh` passes

## Tests
### Unit Tests / Edge Cases
- [ ] Each rejected input returns its exact reason, so it cannot pass for another reason
- [ ] `Compile` returns no regex when it returns a problem
- [ ] A rejected approver spec returns an empty `Spec` and an error

## Out of Scope
- Production code. A found difference between Go and Python gets reported, not silently locked in.
- ADR: not needed. No behavior, contract or dependency changes.
