# Specification: GH-39 Go Port 5/8, Agent and Model Proxy

## Business Summary
The factory's core moves to Go. This step moves the job that runs the coding agent and the proxy that guards the model key. Both must behave as before.

## Technical Summary
Port `factory agent` and `factory proxy` from Python to Go, standard library plus `golang.org/x/text` only. Outside-in tests come first and pass on Python. Python stays the reference and does not change.

## Source
https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/39 (part of #2, ADR-0035).

## Problem Statement
The Go program answers `not built yet in Go` for both commands.

## Business Requirements
- Both commands work in the Go program.
- The same input gives the same result in both programs.
- The model key never reaches the agent's container, logs or output.

## Implementation Approach
Port the export, prompt, intake, Claude Code adapter, agent and proxy parts. Where Go cannot copy a Python accident safely, Go refuses, and `docs/notes/go-port-choices.md` lists the case.

## Test Strategy
Outside-in tests with a fake `claude` and a fake model API, on both programs. Carried-over unit tests in Go. No network.

## Non-Functional Requirements
Fail closed. No new dependency. No test switch in the release program.

## Success Criteria
- Outside-in tests for `factory agent` and `factory proxy` pass on both programs.
- `scripts/check.sh` passes.

## Technical Requirements
- Environment allowlist of the agent job and the request allowlist of the proxy are covered by security cases.
- Exit codes, `out/patch`, `out/result.json` and `out/harness.json` match.
