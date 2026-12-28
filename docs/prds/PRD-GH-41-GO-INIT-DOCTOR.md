# PRD: GH-41, Go Port 7/8: `init`, `doctor` and Workflow Rendering

## Business Summary

The factory core is moving to Go, so a project needs no Python to run it. This ticket moves project setup, the setup check and the workflow files. People see the same questions, files, messages and results as before.

## Technical Summary

Port `factory/repoblob.py`, `assess.py`, `init_cmd.py`, `doctor.py` and `workflow.py` to Go. Wire `init` and `doctor` into `internal/cli`. Write outside-in tests first; they pass on Python, then on Go. The workflow templates and definition-of-done defaults become generated copies that Go embeds.

## Source

- Issue #41, part of #2.
- ADR-0035 (port in job order, Python stays the reference). ADR-0029 (`init`).

## Problem Statement

- The Go program cannot set up a project. `init` and `doctor` print `not built yet in Go`.
- No Go code renders or lints the workflow files.
- No outside-in test covers `init`, `doctor` or the workflows. Only two cases exist in `tests/blackbox/test_init.py`.

## Business Requirements

- A person sets up a project with the Go program and gets the same questions, report, diff and files.
- `init` writes nothing until the person applies the draft it showed.
- `doctor` reports the same passes and failures in the same words.
- Workflow files rendered by both programs are identical. Both lints find the same problems.
- The project under setup is untrusted. No code of it runs. No token is asked for. A secret the scan finds is named by path, never shown.

## Special Instructions

None.

## Implementation Approach

1. Outside-in tests for `init`, `doctor`, rendering and lint. Run them on Python.
2. Port in this order: blob reader, workflow render and lint, assessment, `doctor`, `init`.
3. Expose render and lint through the test-only probe. No command shows them.
4. Carry the unit tests over to Go.
5. Add the new test modules to `GO_MODULES` in `scripts/check.sh`.

## Test Strategy

- Both programs run on the same temporary Git repos. Compare exit codes, stdout, stderr, written files and hashes.
- Drive the question flow through a pseudo terminal.
- A draft from one program applies with the other.
- Generated input compares the diff, CODEOWNERS matching, path escaping and the lint.

## Non-Functional Requirements

- Go standard library plus `golang.org/x/text` only. No new dependency.
- Fail closed, as Python does.
- Tests use no network.

## Success Criteria

- Outside-in tests for `init`, `doctor` and the rendered workflows pass on both programs.
- `scripts/check.sh` passes.
- The Python core is unchanged in behavior.

## Technical Requirements

- **Same output.** Exit codes, stdout, `factory: ...` messages, file bytes, file modes and the init hash are equal.
- **CLI.** `init`, `--scan`, `--apply <hash>`, `--review-docs` (exit 4), `--scan` with a hash (exit 1), a bad or empty hash (exit 2), no terminal (exit 4). The repo and the committed config are read before the terminal check, so a non-repo exits 1. `doctor` exits 3 when any check fails; the host checks always fail today, so it never exits 0. A crash exits 1. Neither has the init gate.
- **JSON.** `init`, `doctor` and the draft read JSON leniently, as `json.loads` does. The config is written as `json.dumps(indent=2, ensure_ascii=False)` writes it, keys in their order.
- **Text rules as Python has them.** `splitlines` with its extra line breaks, universal newlines for the old side of the diff, Unicode `\s` and `\b`, `fnmatch` (`*` crosses `/`), sorting by code point, and `\udcxx` for a path byte that is not UTF-8.
- **Diff.** Byte-equal to Python's `difflib.unified_diff`, without a "No newline" line, with the junk rule for a new side of 200 lines or more.
- **Regex answers.** Go refuses a `key_pattern` or `build_paths` answer outside the common subset of ADR-0038. Python accepts some of them; such a config then fails `config validate`. Recorded as a difference.
- **Terminal check.** `/dev/null` is not a terminal. Without a new dependency.
- **Repo reading.** A temporary bare Git folder with `alternates`, an environment built from scratch, no system, global or repo config, no hooks, `git` from absolute `PATH` entries. Symlinks and submodules are listed, never read. HEAD, refs and `.git/config` are read as data. "Missing" and "empty" stay apart.
- **Writes.** Repo files go through no link: a new temporary file in the checked folder, then a rename. The draft is under `~/.factory/drafts`, mode 0600, named from the resolved repo path, the same in both programs. Go also writes the draft through a new temporary file and refuses an empty or relative `HOME`.
- **Shipped files.** `scripts/export_shipped.py` also copies `factory/templates/github/` and `factory/defaults/dod/` for Go to embed. A test fails when a copy is out of date.
- **Gaps in Python.** Copy them and record them in `docs/notes/go-port-choices.md`. A fix that changes a check, a guard decision or the `init` contract needs an approved ADR (ADR-0036) and is not part of this ticket.
- **Out of scope.** Templates that run the compiled file, the release build and removing Python (all #42).
