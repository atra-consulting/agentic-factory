# Implementation Plan: GH-41-GO-INIT-DOCTOR

## Business Summary

The Go program learns to set up a project and to check that setup. It writes the same files and shows the same messages as the Python program. A project then needs no Python for setup.

## Technical Summary

Outside-in tests come first and pass on Python. Then `repoblob`, `workflow`, `assess`, `doctor` and `init` move to Go packages, wired into `internal/cli`. Templates and definition-of-done files become generated copies under `internal/shipped`. The main risks are byte parity (`difflib`, Python text rules, non-UTF-8 paths) and copying how Python reads a hostile repo. No behavior of Python changes. No new dependency. No new ADR: a port under ADR-0035.

## Test Command

`scripts/check.sh`

## Tasks

### 1. Outside-In Tests on Python
**Agent:** direct
**Model:** n/a

- [ ] `tests/blackbox/repos.py`: build a project repo with fixed dates and names, so HEAD is the same every run. Git plumbing (`update-index --index-info`) for names macOS cannot create. A pseudo terminal helper, as `harness.factory` closes stdin.
- [ ] Write every edge case below here, before its part is ported. Pin the copied gaps: non-UTF-8, over 1 MB and symlinked committed config; empty, non-UTF-8 and symlinked CODEOWNERS; empty DoD file; `.claude` as a symlinked folder; lint bypasses.
- [ ] `tests/blackbox/test_init.py`: add `--scan`, the question flow on a pseudo terminal, `--apply`, refusals, exit codes, file bytes and modes.
- [ ] `tests/blackbox/test_doctor.py`: ready project, each failing row, YouTrack, `null` config, broken shapes, non-repo.
- [ ] `tests/blackbox/test_workflow.py`: probe ops `workflow_render`, `workflow_lint`.
- [ ] `tests/blackbox/probe.py`: ops `workflow_render`, `workflow_lint`, `codeowners_cover`, `fnmatch`, `udiff`, `escape`. `codeowners` is taken.
- [ ] Run the new modules on Python. All pass.

### 2. Shipped Files and Python Text Rules
**Agent:** direct
**Model:** n/a

- [ ] `scripts/export_shipped.py`: copy `factory/templates/github/*.yml` and `factory/defaults/dod/*.md` to `internal/shipped/files/`. `tests/test_go_shipped.py` fails on a stale or extra copy.
- [ ] `internal/shipped`: `//go:embed files`, `Template(name)`, `DoD(name)`.
- [ ] `internal/pycompat`: `UnifiedDiff` (with `SequenceMatcher` and autojunk), `FnMatch`, `SplitLinesKeep`, `Newlines` (universal), `DecodeReplace` (moved from `httpclient`), `CompareSurrogate`, `Lower` with final sigma where needed.
- [ ] `internal/strictjson`: `Object.Delete`.
- [ ] `cmd/factory-probe`: the same new ops, test only, added with each part.

### 3. Repo Reader and Workflow
**Agent:** direct
**Model:** n/a

- [ ] `internal/repoblob`: `GitDir`, `HeadCommit`, `RemoteRepo`, `Open`, `Files`, `Read` (missing differs from empty), `ReadText`, `Close`. Env from scratch; `git` through `export.Look`; same `-c` flags.
- [ ] `internal/workflow`: `Render`, `Lint`, `Jobs`, run blocks. Unicode spaces and word boundaries by hand. The placeholder look-behind by hand.

### 4. Assessment and `doctor`
**Agent:** direct
**Model:** n/a

- [ ] `internal/assess`: all rules of `factory/assess.py`, `Report`, `Escape`. Regexes with Python's `$` and `İ` folding. `check.SecretPatterns` exported; `check.Loosens` reused.
- [ ] `internal/doctor`: `Checks`, `CodeownersCover`, `Run`. Broken shapes exit 1, as Python's crash.

### 5. `init` and the Command Line
**Agent:** direct
**Model:** n/a

- [ ] `internal/initcmd`: detect, questions, skeleton, propose, hash, diff, draft, apply, safe writes. Lenient JSON keeps lone surrogates; text that is not UTF-8 is never hashed or written (exit 1, as Python).
- [ ] `internal/cli/setup.go`: `init` and `doctor`. `tty_linux.go`, `tty_darwin.go`, `tty_other.go` for the terminal check. A panic in either command exits 1, never 2.

### 6. Unit Tests, Parity and Docs
**Agent:** direct
**Model:** n/a

- [ ] Go unit tests for `pycompat` (diff, fnmatch), `workflow`, `assess`, `doctor`, `initcmd`, carried over from `tests/test_init_doctor.py` and `tests/test_workflow.py`.
- [ ] `tests/blackbox/test_setup_parity.py`: both programs on generated repos and probe input. A draft from one applies with the other.
- [ ] `scripts/check.sh`: add `test_init test_doctor test_workflow test_setup_parity` to `GO_MODULES`.
- [ ] `docs/notes/go-port-choices.md`: differences and the gaps Python has. `README.md`, `AGENTS.md`: ported list.

### 7. Verification
**Agent:** direct
**Model:** n/a

- [ ] `scripts/check.sh`.
- [ ] `GOOS=linux` and `GOOS=darwin` builds, `amd64` and `arm64`.
- [ ] Python files under `factory/` unchanged.

## Tests

### Unit Tests
- [ ] `UnifiedDiff` equals Python on random inputs, including 200 lines and more, and no final newline.
- [ ] `FnMatch` equals `fnmatchcase` on random patterns.
- [ ] Lint: unpinned action, expression in `run:`, wrong secret, wrong environment, artifact pattern, leftover placeholder, warnings.
- [ ] Render: bad values refused with the same words; missing value refused.

### Integration Tests
- [ ] `init` on a healthy repo: scan, ask, apply; six DoD files, config, assessment.
- [ ] Unknown answers leave nulls and no `init` block. An existing config asks only for nulls.
- [ ] `doctor` on a ready and on a broken project.

### Edge Cases
- [ ] Apply with another hash, a moved HEAD, an edited target, a symlinked folder or target, a planted temp link, no draft, a broken draft.
- [ ] CRLF old config, U+2028 in a config string, a `.ΟΔΟΣ` extension, a symlink and a submodule in build paths, a config over 1 MB.
- [ ] Paths with a bidi character, a byte that is not UTF-8, a newline, ESC and a backtick. A matched secret's value appears in no output, report or draft.
- [ ] `/dev/null` as stdin; EOF at a question; five bad answers.
- [ ] Error order: non-repo without a terminal (1), invalid committed config (4), `--scan --apply ""` (2), `null` config, duplicate keys and NaN, `\ud800` in `test_command`, dangling `.factory/dod/spec.md` link (2).
- [ ] Draft: edited config with the old hash, missing or wrong-typed `config`, another HEAD, planted `init-<tag>.tmp` link. Nothing written, never exit 0.
- [ ] `--repo` through a symlink and `link/..`: same draft name in both programs. Empty or relative `HOME`: Go refuses. Modes under another umask.
- [ ] Go only, outside the random comparison: `^src/(?=x)` and `\d+` answers are refused. A committed `build_paths` pattern Go cannot compile is not skipped.
- [ ] A symlinked or oversized `.claude/settings.json` gives a blocker and `enabled: false`.
- [ ] Repo hooks and `core.fsmonitor` do not run. A hostile `GIT_DIR`, `GIT_CONFIG_COUNT`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, global config and a planted `./git` change nothing.
