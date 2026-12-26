# Implementation Plan: GH-40-GO-CHECK-PUBLISH

## Business Summary
Move the safety checks, the test run, publishing and failure handling to Go. Behavior stays the same.

## Technical Summary
New Go packages for the patch parser, check rows, test runner, publish and failure. Python regexes with lookarounds become hand-written matchers with the same Unicode behavior. Main risk: parity in the content rules.

## Test Command
`scripts/check.sh`

## Tasks
### 1. Outside-in tests
**Agent:** direct
**Model:** n/a

- [ ] `tests/blackbox/test_check.py`: every check row, exit 0/1/3/4/7, `out/verdict.json` byte for byte
- [ ] `tests/blackbox/test_run_tests.py`: pass, fail twice (6), flaky, empty patch, trial, bad patch
- [ ] `tests/blackbox/test_publish.py`: intent, spec, questions, build, re-verification stop, lease
- [ ] `tests/blackbox/test_failure.py`: exit table, ADR-0041, ADR-0042, ADR-0047
- [ ] All pass on Python

### 2. Port
**Agent:** direct
**Model:** n/a

- [ ] `internal/patch`
- [ ] `internal/check`
- [ ] `internal/export`: apply, apply-check, read files, skipped names
- [ ] `internal/runtests`
- [ ] `internal/publish`, `internal/failure`
- [ ] `internal/cli`: the four commands
- [ ] `scripts/check.sh`: add the modules to `GO_MODULES`

### 3. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh`
- [ ] parity-reviewer and security-reviewer on the branch diff

## Tests
### Unit Tests
- [ ] Patch parser refusals
- [ ] Content rule matchers, with the Unicode cases of Python `re`
### Edge Cases
- [ ] Lenient JSON of the harness settings scan
- [ ] Test command split and shell characters
