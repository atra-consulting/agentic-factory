# Implementation Plan: GH-39

## Business Summary
The Go program learns to run the coding agent and to guard the model key, as the old program does.

## Technical Summary
Outside-in tests first, passing on Python. Then new Go packages `export`, `prompt`, `intake`, `claudecode`, `agent` and `proxy`, wired into `internal/cli`. The proxy upstream is replaceable only through `cli.Options`, which the release program leaves empty. Main risks: tar unpacking, what reaches the child process, and HTTP parsing differences in the proxy.

## Test Command
`scripts/check.sh`

## Tasks
### 1. Outside-In Tests
**Agent:** direct
**Model:** n/a

- [ ] `tests/blackbox/test_agent.py`: fake `claude` script on `PATH` that records argv, environment and stdin.
- [ ] `tests/blackbox/test_proxy.py`: fake model API, real `factory proxy` process.
- [ ] Redirect the proxy upstream in `launch_py.py` and the Go probe only.

### 2. Go Port
**Agent:** direct
**Model:** n/a

- [ ] `internal/export`: unpack with the checks of `factory/export.py` and the `data` filter, baseline and patch.
- [ ] `internal/prompt`, `internal/intake`, `internal/claudecode`, `internal/agent`, `internal/proxy`.
- [ ] `strictjson`: compact output and indent width 1.
- [ ] `internal/cli`: `agent`, `proxy`.
- [ ] `scripts/check.sh`: add `test_agent`, `test_proxy` to `GO_MODULES`.
- [ ] Docs: `go-port-choices.md`, `AGENTS.md`, `README.md`.

### 3. Verification
**Agent:** parity-reviewer, security-reviewer
**Model:** opus — security-relevant

- [ ] `scripts/check.sh`, review, fix.

## Tests
### Unit Tests / Integration Tests / Edge Cases
- [ ] Agent: intent ready and not ready, spec run with patch, wrong environment, missing token, bad model URL, changed ticket, harness error, bad tar entries.
- [ ] Proxy: forwards a re-serialized body with the real key, every refusal of `tests/test_proxy.py`, streaming, upstream error status.
