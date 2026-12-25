# Specification: GH-68 Stop Survives Comment Changes

## Business Summary

A stopped ticket should stay stopped until a trusted person restarts it. Today, someone without that right can restart it by changing or deleting one comment. That starts a paid AI run that nobody approved. This change closes the gap.

## Technical Summary

`decide` and `reverify` learn about a stop from the `stop` marker comment only. We add the label history as a second source and refuse any edited bot comment. Both programs change the same way. See ADR-0041.

## Source

[GH-68](https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/68). Found by the security review of GH-38 (`docs/reviews/REVIEW-gh-38-go-guard-fetch.md`).

## Problem Statement

- An edited `stop` comment with no marker left passes the edit check.
- A deleted `stop` comment leaves nothing in the comment list.
- In both cases the guard starts a run after anyone moves the label back.

## Business Requirements

1. After a stop, only a Gate 1 person can restart the ticket.
2. Editing or deleting comments does not restart it.
3. A stop that a person sets by hand holds too.
4. A normal restart by a Gate 1 person works as before.

## Implementation Approach

- Treat "the stopped label was added after the last reset" as a stop.
- Add the stopped label first, then post the comment even if that failed, then remove other labels.
- Never let another state move remove a stop.
- Refuse an edited bot comment on a factory ticket, with or without a marker.
- Apply the same rules before publish.

## Test Strategy

- Tests for the edited and the deleted `stop` comment, on both programs.
- Tests that a Gate 1 reset still works, also when both events share a second.
- Outside-in tests in `tests/blackbox/`.

## Non-Functional Requirements

- Fail closed.
- No new token, call, dependency or config key.
- Same output and exit codes in Python and Go.

## Success Criteria

- The three rows of the GH-68 table answer "not run" for edited and deleted comments.
- `scripts/check.sh` passes.

## Technical Requirements

- Order stop and reset by position in the sorted label history, not by timestamp.
- Out of scope: deleted `start` markers (run cap and lock), and the other items under "Remaining Issues" in the GH-38 review.
