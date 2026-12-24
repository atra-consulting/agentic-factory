# PRD: Go Port 3/8, GitHub and YouTrack Connections

## Business Summary

The factory moves from Python to Go, one part at a time. This part is how the factory talks to GitHub and YouTrack. Nothing changes for people who use the factory. The new program must behave like the old one, including its safety rules.

## Technical Summary

Port `factory/http.py`, `factory/adapters/` and `factory/trackers.py` to Go, standard library only. Judge both programs with the same outside-in tests through the test-only probes. No command changes.

## Source

GitHub issue #37, part of #2. ADR-0035, ADR-0039. Design 6.1 to 6.3, 11.4, 12.4, 17.1.

## Problem Statement

The Go program cannot reach a tracker or a code host. `guard` and `fetch` (GH-38) need that.

## Business Requirements

- The Go program reads and writes tickets and pull requests like the Python program.
- A secret token never shows up in a message or a log.
- The token never goes to another server.
- A broken or oversized answer stops the run. The program never guesses.

## Implementation Approach

1. Write outside-in tests first. They pass on Python.
2. Port the HTTPS client, the three adapters and the tracker choice.
3. Add the matching probe operations in Go until the same tests pass.
4. Carry over the unit tests.

## Test Strategy

- Outside-in: a scripted local fake serves GitHub, codeload and YouTrack. It records each request. The tests compare results, errors, exit codes, log lines, waits and requests.
- Go unit tests with a fake transport, mirroring the Python unit tests.
- Go tests for the real transport against a local TLS server: no proxy, no redirects, https only.

## Non-Functional Requirements

- HTTPS only, default TLS checks, no proxies.
- Retries, wait caps, size caps, page caps and redirect rules equal the Python values.
- Every transport failure exits 5.
- Release builds hold no test switch.

## Success Criteria

- The new outside-in tests pass on both programs.
- All existing tests stay green.
- CI runs the new module on the Go program.
- The Python core does not change.

## Technical Requirements

- No new dependency (ADR-0035, ADR-0037).
- `net/http` with `Proxy: nil`, HTTP/1.1, no keep-alive, no transparent compression, no redirect following.
- Timeouts apply per step and per idle read, as with `urllib`. No deadline for the whole download.
- Error type names in messages match Python's where Go can tell them apart.
- No ADR needed: the port implements ADR-0035 and ADR-0039 and changes no contract. A needed behavior change would stop the work for an ADR (ADR-0036).
