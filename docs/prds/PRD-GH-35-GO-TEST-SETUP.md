# Specification: Outside-In Tests and Go Project (GH-35)

## Business Summary

We are moving the factory's core from Python to Go. Before moving anything, we need a way to prove the new program behaves like the old one. This work builds that proof, plus the empty Go project it will grow in. Nothing changes for people who use the factory.

## Technical Summary

A test harness runs the built `factory` program as a separate process, against a local fake of GitHub. First tests cover command-line use and exit codes, on Python. A minimal Go program builds in CI, and the harness can run against it. ADR-0035 changes to "tests per part".

## Source

- [Issue #35](https://github.com/atra-consulting/ksilz-atra-agent-factory/issues/35), part 1 of 8 of #2.
- ADR-0035 (core language is Go).
- Design section 17.1 (core language) and 11.4 (commands and exit codes).

## Problem Statement

Most of today's tests look inside the Python code. They cannot judge a Go program. Without tests that look only from outside, we cannot tell whether the Go version does the same things.

## Business Requirements

1. The same tests can judge the Python program or the Go program. One setting picks which.
2. The tests use a stand-in for GitHub. They need no network, account or secret.
3. The first tests cover commands and exit codes. They pass on Python.
4. A Go project exists. Every change builds it automatically.
5. The Go version is chosen and written down.
6. The recorded decision says: each part gets its outside-in tests just before it moves to Go.
7. The program we ship gains no test switch. Nobody can point a released program at a fake GitHub.

## Special Instructions

None.

## Implementation Approach

- **Harness:** it starts the program in a temporary project folder, passes input files and settings, and reads back exit code, messages and output files.
- **Fake GitHub:** a small local web server that answers with saved sample replies and records what it was asked.
- **Pointing the program at the fake:** a test-only starter wraps the Python program and redirects its web calls. The shipped code stays unchanged. Go gets the same ability later through a test-only build that releases never include.
- **Go project:** the smallest program that answers "which version are you?". Every other command reports "not built yet" and fails.
- **ADR-0035:** edited in place, because it is still only proposed.

## Test Strategy

- New outside-in tests run on Python, in CI and on a laptop.
- One version test also runs against the Go program.
- Existing Python tests stay and keep passing.
- Each new test is checked once to fail when the expected result is wrong.

## Non-Functional Requirements

- Standard libraries only, in Python and Go.
- Tests are repeatable and need no internet.
- The whole outside-in run takes under a minute.

## Success Criteria

- CI is green: old tests, outside-in tests on Python, Go build and Go version test.
- Switching the program under test needs one setting and no test changes.
- The shipped Python program is byte for byte what it was.

## Left for Later Tickets

- The stand-in for Git pushes and downloads, needed by the guard and publish tests (#38, #40). The "ignored" exit code (10) waits with it.
- The test-only Go build that talks to the fake (#37).
- The design document still says "all tests first". It lives in another pull request (#5) and repository.

## Technical Requirements

- Harness and tests in `tests/blackbox/`, `unittest`, run by `python3 -I -m unittest discover -s tests -t .`.
- Program under test set by environment variable `FACTORY_UNDER_TEST`: unset means a zipapp freshly built into a temp folder, run through the test starter; a path means that binary.
- Fake GitHub on `127.0.0.1`, `http.server`, reusing `tests/fixtures/github/`.
- The test starter lives under `tests/`, redirects `https://api.github.com` to the fake, and removes its own variable before `cli.main`, because unknown `FACTORY_*` names abort a job.
- Exit codes covered: 0, 1, 2, 3, 4, 5, 7. Code 6 if `run-tests` can be driven with fixture files alone; code 10 later.
- Each test is marked by the port ticket that owns it, so later tickets can run their part against Go.
- Go 1.27 (local toolchain is 1.27.5). `go.mod` at the root, module `github.com/atra-consulting/ksilz-atra-agent-factory`, main package in `cmd/factory`.
- CI job: `gofmt` check, `go vet`, `go test`, build for Linux and macOS on amd64 and arm64.
