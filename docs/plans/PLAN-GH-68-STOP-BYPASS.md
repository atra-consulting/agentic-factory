# Implementation Plan: GH-68-STOP-BYPASS

## Business Summary

A stopped ticket stays stopped until a trusted person restarts it, even if someone changes or deletes comments. This stops unapproved, paid AI runs.

## Technical Summary

Python and Go guards read a stop from the label history too. All stop writers add the label, post the comment, then remove other labels. No other move removes a stop. `decide` refuses marker-less edited bot comments on factory tickets. Main risk: the two programs drift apart.

**Blocked:** do not start before a person approves ADR-0041 (ADR-0036).

## Test Command

`scripts/check.sh`

## Tasks

### 1. Outside-In and Unit Tests, Red First
**Agent:** direct
**Model:** n/a

- [ ] `tests/test_guard.py`: edited and deleted `stop`, hand stop, label removed by a non Gate 1 actor, reset after it, same-second events, `test_failed` to `build_failed` resume.
- [ ] `tests/test_guard.py`: marker-less edited bot comment with and without a factory label.
- [ ] Guard refusal, publish and failure job: write order; comment posted when the label add fails; crash between add and remove; terminal stop ignores `expect_from`.
- [ ] A non-terminal move is refused on a ticket with the stopped label.
- [ ] Update the two tests that expect the old behavior: action order in `tests/test_guard.py`, `test_moved_away_keeps_the_stop` in the failure tests.
- [ ] `tests/blackbox/`: edited and deleted `stop` on the guard command, both programs, GitHub and YouTrack.

### 2. Python Reference
**Agent:** direct
**Model:** n/a

- [ ] `factory/guard.py`: a helper that finds a stop in `label_events` by position after the last reset. Use it in `decide` and `reverify`, before the edit check.
- [ ] `factory/guard.py`: marker-less edit refusal when the ticket has a factory label. Order `_refuse` actions label first.
- [ ] `factory/effects.py`: a terminal-stop write with the ADR order; re-read labels before removal (YouTrack); `set_state` refuses to remove a stop.
- [ ] `factory/publish.py`, `factory/failure.py`: use the terminal-stop write, without `expect_from`.

### 3. Go Port
**Agent:** direct
**Model:** n/a

- [ ] `internal/guard/guard.go`: the same helper and rules in the decide and reverify paths.
- [ ] `internal/effects/effects.go`: the same write order and refusal. Publish and failure are not ported yet.

### 4. Docs
**Agent:** direct
**Model:** n/a

- [ ] `docs/factory/03-reference.md`, section 7.6, and `docs/factory/02a-slice-lifecycle.md`, section 8.2.
- [ ] `docs/setup/github.md`: recovery step (a Gate 1 actor adds the stopped label and removes it) and the rollout note.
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
- [ ] A failed label add still posts the `stop` comment and ends with an error.
- [ ] A renamed or deleted stopped label: the old events still count.
