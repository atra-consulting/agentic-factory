# PRD: GH-38 Go Port 4/8: Guard and Fetch

## Business Summary
The factory core moves to Go. This step moves the part that decides if a run may start, and the part that reads the ticket. Both must behave exactly as today, so approvals stay safe.

## Technical Summary
Port the guard rules, the snapshot builder, the effects on the tracker, the local Git mirror, `factory guard` and `factory fetch` to Go. Outside-in tests come first and pass on Python. Python stays the reference.

## Source
GH-38, part of epic #2. ADR-0035. Design 7.5, 7.6, 7.7, 8.8, 11.4, 17.1.

## Problem Statement
The Go program has no `guard` and no `fetch`. It cannot take over a cloud run.

## Business Requirements
- The same ticket history gives the same decision, the same messages on the ticket and the same result code.
- Only approved people can pass a gate, as today.
- A job with a secret it should not hold stops before it reads anything.
- No switch in the released program can send a token to another server.

## Implementation Approach
- Add outside-in tests for `guard` and `fetch` against a fake GitHub and a local Git remote.
- Record the Python unit test cases and replay them on Go.
- Compare both programs on random ticket histories.
- Port package by package: rules first, then Git, then the two commands.

## Test Strategy
Outside-in tests on both programs. Replayed unit cases. Random comparison. Git tests with a local bare repository. No network.

## Non-Functional Requirements
Go standard library and `golang.org/x/text` only. No new dependency. Fail closed.

## Success Criteria
- Outside-in tests for `factory guard` and `factory fetch` pass on both programs.
- `scripts/check.sh` and CI pass.

## Technical Requirements
- Same markers, hashes and exit codes.
- Security cases covered: guard transitions, archive download and unpacking, environment allowlists, no token in Git arguments.
- Out of scope: `check`, `publish`, `agent`, intake (later tickets). `reverify` is part of the guard rules and moves now.
