# Implementation Plan: GH-68-STOP-BYPASS

## Business Summary

A stopped ticket stays stopped until a trusted person restarts it, even if someone changes or deletes comments. This stops unapproved, paid AI runs.

## Technical Summary

Python and Go guards read a stop from the label history too. All stop writers add the label before the comment. `decide` refuses marker-less edited bot comments on factory tickets. Main risk: the two programs drift apart.

**Blocked:** do not start before a person approves ADR-0041 (ADR-0036).

## Test Command

`scripts/check.sh`

## Tasks

### 1. Outside-In and Unit Tests, Red First
**Agent:** direct
**Model:** n/a

- [ ] `tests/test_guard.py`: edited and deleted `stop`, hand stop, label removed by a non Gate 1 actor, reset after it, same-second events, `test_failed` to `build_failed` resume.
- [ ] `tests/test_guard.py`: marker-less edited bot comment with and without a factory label.
- [ ] Failure job and publish: label written first; terminal stop ignores `expect_from`.
- [ ] `tests/blackbox/`: edited and deleted `stop` on the guard command, both programs, GitHub and YouTrack.

### 2. Python Reference
**Agent:** direct
**Model:** n/a

- [ ] `factory/guard.py`: a helper that finds a stop in `label_events` by position after the last reset. Use it in `decide` and `reverify`, before the edit check.
- [ ] `factory/guard.py`: marker-less edit refusal when the ticket has a factory label. Order `_refuse` actions label first.
- [ ] `factory/publish.py`, `factory/failure.py`, `factory/effects.py`: label before comment; terminal stop without `expect_from`.

### 3. Go Port
**Agent:** direct
**Model:** n/a

- [ ] `internal/guard/guard.go`: the same helper and rules in the decide and reverify paths.
- [ ] Go code that applies guard actions: same write order. Publish and failure are not ported yet.

### 4. Docs
**Agent:** direct
**Model:** n/a

- [ ] `docs/factory/02a-slice-lifecycle.md`, sections 7.6 and 8.2.
- [ ] After approval: `Approved by` in ADR-0041, `Changed by` line in ADR-0040.

### 5. Verification
**Agent:** security-reviewer, parity-reviewer
**Model:** sonnet: security-relevant review

- [ ] `scripts/check.sh`.
- [ ] Both reviewers on the diff.

## Tests

### Unit Tests
- [ ] Each row of the GH-68 table gives "no run".

### Integration Tests
- [ ] Both programs give the same output, markers and exit codes.

### Edge Cases
- [ ] A stale failed job on a moved ticket ends in stopped.
- [ ] A `[label add fails]` stop still posts nothing that restarts a run.
