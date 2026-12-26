# GH-40: Go Port of Check, Run-Tests, Publish and Failure

## Business Summary
The factory core moves to Go (epic #2). This step moves the parts that judge the agent's work and act on it. Projects see no change.

## Technical Summary
Port `factory check`, `factory run-tests`, `factory publish` and `factory publish --failure` from Python to Go. Add outside-in tests first. Python stays the reference.

## Source
https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/40 (step 6 of 8, ADR-0035).

## Problem Statement
The Go program answers these four commands with "not built yet". The port cannot finish without them.

## Business Requirements
- Same results for the same input: what passes, what fails, what is posted.
- No new risk: a patch that Python refuses, Go refuses too.

## Implementation Approach
- Outside-in tests in `tests/blackbox/`. They pass on Python first.
- Port the patch parser, the check rows, the test runner, publish and the failure job.
- Reuse the Go packages of #36 to #39.
- Cover the ADR-0041 and ADR-0042 rules from the ticket comments.

## Test Strategy
- Outside-in tests for the four commands on both programs.
- Go unit tests for the parser and the content rules.
- A differential test: odd patches and texts through both programs.

## Non-Functional Requirements
- Go standard library plus `golang.org/x/text` only (ADR-0037).
- Same markers, hashes and exit codes.

## Success Criteria
`scripts/check.sh` passes with the new test modules in `GO_MODULES`.
