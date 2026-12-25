# Implementation Plan: GH-38

## Business Summary
The part of the factory that decides if a run may start, and reads the ticket, moves to Go. It must behave exactly as the Python version does.

## Technical Summary
New Go packages for the guard rules, Git mirror, snapshot, effects, `fetch` and `guard`. The command line moves to `internal/cli`, so the test-only probe can run it with a fake transport. The release binary gets no redirect switch. Main risk: a silent difference in a guard decision. Replayed unit cases and random comparison cover it.

No ADR: a port inside ADR-0035. No decision, contract or trust rule changes.

## Test Command
`scripts/check.sh`

## Tasks
### 1. Outside-in Tests (Python first)
**Agent:** direct
**Model:** n/a

- [ ] `tests/blackbox/test_guard.py`: gate 1 run, refusal, bad key, wrong secret, gated phase with branch and tarball, Git arguments without token
- [ ] `tests/blackbox/test_fetch.py`: add init gate, config, approval cases
- [ ] `harness.py`: with a fake, run the Go CLI through `factory-probe cli`; `git` shim for the local remote

### 2. Rules
**Agent:** direct
**Model:** n/a

- [ ] `internal/roles`, `internal/guard` (decide, reverify)
- [ ] `internal/envrules`: job environment check; runner variable list exported with the shipped lists
- [ ] `internal/pattern`: anchored match with group for `spec_change_re`

### 3. Git and Commands
**Agent:** direct
**Model:** n/a

- [ ] `internal/gitrepo`, `internal/snapshot`, `internal/effects`, `internal/fetch`, `internal/guardcmd`
- [ ] `internal/cli` with `guard` and `fetch`; `cmd/factory` thin; probe ops and `cli` mode

### 4. Test Implementation
**Agent:** direct
**Model:** n/a

- [ ] `scripts/export_cases.py` records guard, reverify and fetch unit cases; a Python test fails on a stale file
- [ ] Both probes: `decide`, `reverify`, `fetch_build`, `job_env`, `codeowners`, `comment_body`
- [ ] Random snapshot comparison in `test_parity.py`
- [ ] Go tests for `gitrepo`, `snapshot`, `guardcmd`, `envrules`
- [ ] Add the new modules to `GO_MODULES` in `scripts/check.sh`

### 5. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh`; parity and security review agents

## Tests
### Unit Tests / Integration Tests / Edge Cases
- [ ] Every transition row in `tests/test_guard.py`, replayed on Go
- [ ] Non-UTF-8 file name on the factory branch fails closed
- [ ] `git` is found through the given `PATH`, never a relative entry
- [ ] Token appears in no argument list
