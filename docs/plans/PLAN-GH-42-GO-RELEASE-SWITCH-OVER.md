# Implementation Plan: GH-42-GO-RELEASE-SWITCH-OVER

## Business Summary

The factory becomes one program that CI releases and anyone can check. The old Python version goes away, so each change is made once. Nothing is released until a person approves the decision, opens the repo and pushes a version tag.

## Technical Summary

First the tests move to Go and Python's answers are frozen. Then Python goes, the workflow templates switch to the binary, and a tag-driven release workflow is added. The main risk is lost coverage: about 900 Python tests must each map to a Go test or a stated reason. The publish job cannot run before the merge and the first tag.

## Test Command

`scripts/check.sh`

## Gate Before Any Code

- [x] A person approves ADR-0059 (`docs/adr/0059-releases-are-built-in-ci-from-a-tag-and-python-goes.md`). Approving this plan is not enough (ADR-0036).

## Tasks

Order differs from the PRD in one point: Python goes before the templates change, so they change once. `scripts/check.sh` passes after every group.

### 1. Outside-In Tests in Go
**Agent:** direct
**Model:** n/a

- [x] `tests/blackbox/*_test.go`: harness with a clean environment. It builds program and probe unless `FACTORY_UNDER_TEST` and `FACTORY_PROBE` name them. Fake API, fake GitHub, job files, Git repos.
- [x] Pseudo terminal for `init`, with `syscall` only, for linux and darwin.
- [x] Port the modules in job order: version, usage, config, formats, connections, guard, fetch, agent, proxy, check, run-tests, publish, failure, init, doctor, workflow.
- [x] For each module: same cases, run against the Go build, break one behavior to see it fail.
- [x] The fake `claude` is the test binary run again, not a Python script.
- [x] `scripts/check.sh` uses `go test -count=1`. The cache does not see changes to the built program.
- [x] `test_connections` stays outside-in on the probe operations.
- [x] `docs/notes/go-port-test-map.md`: Python test, Go twin or reason.

### 2. Coverage From the In-Process Python Tests
**Agent:** direct
**Model:** n/a

- [x] For each `tests/test_*.py`, find the Go test that covers each case. Add the missing ones to `internal/*/…_test.go`.
- [x] Trust tests first: guard, check, patch, export, env rules, HTTP, proxy.
- [x] A difference in behavior found here is a finding. Fix Go to match Python, and note it.

### 3. Golden Files and Measurements (Last Use of Python)
**Agent:** direct
**Model:** n/a

- [x] Freeze golden files with inputs and answers, on Python 3.13, compressed in `testdata/`: the generated cases of `test_parity`, `test_guard_parity` and `test_setup_parity`, the calls `test_guard_parity` records from `test_guard`, `test_fetch` and `test_snapshot`, and its `small_cases()`. Go tests replay them.
- [x] Whole-program `init`, `doctor` and `--apply` comparisons: freeze output and files for fixed fixture repos, temp paths replaced.
- [x] Render and mismatch cases depend on the templates, which change in group 5. Write them as Go cases instead.
- [x] Check by script that every Python test name is in the test map. Delete nothing before it passes.
- [x] Measure wall time and peak memory per command, Python against Go, with `/usr/bin/time -l` on this Mac over the same test inputs. Record in `docs/notes/go-port-measurements.md`.

### 4. Remove Python
**Agent:** direct
**Model:** n/a

- [x] Delete `factory/`, `tests/*.py`, `tests/blackbox/*.py`, `scripts/build_pyz.py`, `scripts/export_shipped.py`, `.claude/agents/parity-reviewer.md`.
- [x] `internal/shipped/`: now the source. Move the reasons from `factory/shipped.py` into Go comments. `shipped.json` stays byte-identical.
- [x] `scripts/probe_youtrack.py` becomes `cmd/probe-youtrack`, read-only, never released.
- [x] `cmd/factory-probe` stays as it is, without its Python twin.
- [x] A Go test pins the lists in `shipped.json` and fails on a removed or unknown key.
- [x] Port `test_ci_pins` and `test_check_script` to Go. Simplify `scripts/check.sh`.
- [x] `.github/workflows/test.yml`: drop the `test` matrix job and Python setup.
- [x] `security-reviewer.md`: take over the `run` wrapper, new paths. `CLAUDE.md`: agent table.

### 5. Switch the Workflow Templates
**Agent:** direct
**Model:** n/a

- [x] `internal/shipped/files/workflows/factory.yml`: download to `$RUNNER_TEMP/factory-core`, check the sha256, then `chmod 0755`. Mount it read-only as `/opt/factory/factory` in proxy, agent and test containers.
- [x] Workflow lint and `doctor` tests follow the new lines.
- [x] `docs/setup/github.md`: image rules (CA certificates in the proxy image), how to verify a release before pinning its hash, owner settings. `youtrack.md` and `harness.Dockerfile`: no Python.

### 6. Build and Release
**Agent:** direct
**Model:** n/a

- [x] `scripts/build.sh <version> <dir>`: four files and `SHA256SUMS`, flags as ADR-0059. It takes only a full `X.Y.Z` form or the default.
- [x] `internal/cli`: `version` becomes a variable set at link time. Default stays `0.1.0.dev0`.
- [x] `go.mod`: exact Go version.
- [x] CI `go` job: build twice from two folders, each with an empty `GOCACHE`, compare.
- [x] `.github/workflows/release.yml`: check job (read only, tag form, tag on `main`, `scripts/check.sh`), build job (read only, no cache, no tests, two builds, version check) and publish job (no checkout, attest, then create the release). Tag only through `env:`. Actions pinned by SHA.

### 7. Docs
**Agent:** direct
**Model:** n/a

- [x] `README.md`, `AGENTS.md`, design 17.1 and OQ 42, `docs/notes/` (old notes marked as history).
- [x] `Changed by` lines on ADR-0028 and ADR-0035. ADR-0059 to `Accepted` only when built and checked.

### 8. Verification
**Agent:** direct
**Model:** n/a

- [x] `scripts/check.sh` on this Mac: the whole suite runs on the darwin/arm64 build.
- [x] `git ls-files '*.py'` is empty. No `python` or `.pyz` left in templates and setup docs.
- [x] CI passes. Its linux/amd64 sha256 equals the one built on this Mac with the same version. (Version `dev`: `8a3d67d7…5221a` in CI and on the Mac; the other three match too.)
- [x] Render the templates with a local build and lint them.

## Reviews

- Groups 1 to 3: `parity-reviewer`, while Python still exists. This is its last use.
- `security-reviewer`: groups 1 to 3 and the test map together, before group 4. Then groups 4, 5 and 6.

## Tests

### Unit Tests
- [x] Every row of the test map has a Go test or a reason.
- [x] Golden files: guard decisions, config results and setup output match Python's frozen answers.

### Integration Tests
- [x] Each command against the fake API, as before.
- [x] `release.yml` rules: publish job has no checkout and no `run` of repo code, only it has write rights, every action is pinned.
- [x] Templates: hash check comes before `chmod` and before any run.

### Edge Cases
- [x] The release file holds no `FACTORY_TEST_` string.
- [x] Bad tag forms and a tag off `main` stop the release.
- [x] Two builds from different paths give equal bytes.

## Owner Steps (No Agent Does These)

1. Approve ADR-0059.
2. Before the merge: change required checks on `main` to `go` only.
3. Before the first tag: make the repo public, add the `v*` tag ruleset, immutable releases, fork run approval, secret scanning.
4. After the merge: push `v0.1.0`. A failed attestation means no release.
