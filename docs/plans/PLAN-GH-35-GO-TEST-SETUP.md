# Implementation Plan: GH-35-GO-TEST-SETUP

## Business Summary
We build tests that judge the factory program only from outside, so the Go version can be held to the same bar as the Python version. We also add the empty Go project. The shipped program does not change.

## Technical Summary
`tests/blackbox/` runs the program as a subprocess with a clean environment, against a local HTTP fake of GitHub. A test-only starter redirects the Python program's GitHub calls, so `factory/` stays untouched. A minimal Go program answers `--version` and CI builds it. Main risk: the environment allowlist aborts on unexpected variables, which may behave differently on macOS and Linux.

## Test Command
`python3 -I -m unittest discover -s tests -t .`

## Tasks
### 1. Harness
**Agent:** none (direct)
**Model:** session model — no project agents

- [ ] `tests/blackbox/__init__.py`, so the normal test command picks the folder up.
- [ ] `tests/blackbox/harness.py`: temp project (`.factory/config.json`, DoD files, assessment), `in/` and `out/` folders, run with a clean environment (`PATH`, `HOME`, `TMPDIR`, `LANG` plus what the test passes), return exit code, stdout, stderr. Program choice: `FACTORY_UNDER_TEST` set to a path runs that binary. Unset builds the zipapp into a temp folder once and runs it through the starter. No import of `factory`.
- [ ] `tests/blackbox/launch_py.py`: put the zipapp on `sys.path`, read and remove `FACTORY_TEST_GITHUB`, redirect `https://api.github.com` in `UrllibTransport.send` to it, call `factory.cli.main`.
- [ ] `tests/blackbox/fake_github.py`: `http.server` on `127.0.0.1`, route table (REST path or GraphQL query name to fixture file and status), request log, 404 for anything unknown. Covers tracker and code host REST routes.

### 2. Test Implementation
**Agent:** none (direct)
**Model:** session model — no project agents

Each module names its port ticket in its docstring.

- [ ] `test_version.py` (#36): `--version` exits 0 and prints `factory <version>`. The one module that runs against Go today.
- [ ] `test_config.py` (#36): validate ok (0), bad key with its path (4), `--json` shape, missing file (4), duplicate key (4), `show --json` (0).
- [ ] `test_usage.py` (#36): no command, unknown command, `publish --local --failure`, `publish --local` not built: all 1.
- [ ] `test_fetch.py` (#38): success writes `in/ticket.json` and `in/comments.json` (0) with a literal ticket hash; changed ticket (3); issue not found (5); unexpected secret variable (1).
- [ ] `test_checks.py` (#40): `check` on an intent run with no patch (3, `out/verdict.json`); `run-tests` passing (0) and failing twice (6), with a `base.tar` built by the test.
- [ ] `test_init.py` (#41): `guard` before init (7, one line, fake got no request); `init --apply` with a bad hash (2).
- [ ] `test_fake_github.py`: the fake serves a code host route and logs the request.
- [ ] Exit code 10 is not covered. It needs `guard` with Git (#38).

### 3. Go Project
**Agent:** none (direct)
**Model:** session model — no project agents

- [ ] `go.mod` (Go 1.27), `cmd/factory/main.go`: `--version` prints the same line as Python; everything else says "not built yet in Go" and exits 1.
- [ ] `cmd/factory/main_test.go` for both paths.
- [ ] `.github/workflows/test.yml`: new job `go`: `actions/setup-go` with `go-version-file: go.mod`, `gofmt -l` must be empty, `go vet`, `go test`, build linux and darwin on amd64 and arm64 with `CGO_ENABLED=0`, then `test_version` with `FACTORY_UNDER_TEST` pointing at the linux/amd64 file.

### 4. Documents
**Agent:** none (direct)
**Model:** session model — no project agents

- [ ] ADR-0035: outside-in tests are written per part, before that part is ported. Record Go 1.27 in place of the open Go version question.
- [ ] `README.md`: layout rows, Go and outside-in test commands, rules line.
- [ ] PRD technical line: the harness builds a fresh zipapp in a temp folder, not `dist/`.

### 5. Verification
**Agent:** none (direct)
**Model:** session model — no project agents

- [ ] Full test command passes on Python 3.13 and 3.12 (`uv run --python 3.12` if present).
- [ ] Go: `gofmt -l`, `go vet`, `go test`, four builds, `test_version` against the Go binary.
- [ ] Break one expected value in each new module once; the test must fail.
- [ ] `git diff` shows no change under `factory/`.
- [ ] CI green on the pull request.

## Tests
### Outside-In Tests
- [ ] As listed in task 2: exit codes 0 to 7.

### Edge Cases
- [ ] `FACTORY_UNDER_TEST` pointing at a missing file fails loudly, not skips.
- [ ] A request the fake does not know fails the test, not the network.
