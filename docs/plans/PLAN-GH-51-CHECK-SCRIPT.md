# Implementation Plan: GH-51-CHECK-SCRIPT

## Business Summary
One command runs every test and check. Developers and the build server use the same command. So both check the same things.

## Technical Summary
New `scripts/check.sh` with three modes: no argument (all), `python`, `go`. The two CI jobs call one mode each. The ported module list moves into the script. Job names and the Python matrix stay, so the required checks on `main` stay valid. Main risk: a step that fails without failing the script.

## ADR
No ADR. The ticket changes developer tooling and CI steps only. It changes no job boundary, gate, contract or dependency (ADR-0036).

## Test Command
`python3 -I -m unittest discover -s tests -t . && gofmt -l . && go vet ./... && go test ./...`

After Task 1: `scripts/check.sh`.

## Tasks
### 1. Script
**Agent:** direct (no coding agents)
**Model:** session model — direct mode

- [ ] `scripts/check.sh`, executable, `bash`, `set -euo pipefail`, runs from the repo root.
- [ ] `python`: `python3 -I` unit tests, without `FACTORY_UNDER_TEST` and `FACTORY_PROBE`.
- [ ] `go`: `gofmt -l .` empty, `go vet`, `go test`, build program and probe into a temp folder, outside-in modules.
- [ ] Build with `CGO_ENABLED=0 -trimpath`, as for the release.
- [ ] Unknown or extra argument: usage error, exit 1.

### 2. CI
**Agent:** direct
**Model:** session model — direct mode

- [ ] `test` job: `scripts/check.sh python`. Keep the zipapp smoke test.
- [ ] `go` job: `scripts/check.sh go`. Keep the cross build of all targets.

### 3. Docs
**Agent:** direct
**Model:** session model — direct mode

- [ ] `AGENTS.md` Test Commands: use the script.
- [ ] `README.md`: point to the script. Drop the module list. Add the file to the layout table.

### 4. Verification
**Agent:** direct
**Model:** session model — direct mode

- [ ] Run `scripts/check.sh`.
- [ ] CI green on the pull request.

## Tests
### Unit Tests
`tests/test_check_script.py`, with stub `python3`, `go` and `gofmt` on `PATH`:

- [ ] All steps run, in all mode.
- [ ] Each failing step makes the script fail.
- [ ] Unformatted Go files make the script fail.
- [ ] `python` and `go` modes run only their own steps.
- [ ] Unknown argument fails and runs nothing.
- [ ] CI workflow calls both modes and holds no module list.
