# ADR-0013: Agent Gets Only the Model Token and Returns a Patch

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 6.7; `docs/factory/02b-slice-runtime.md`, sections 9.1 and 12.5
- **Changed by:** [ADR-0061](0061-only-files-and-folders-leave-a-job-that-ran-a-container.md): the `agent` and `test` jobs check `out/` before they upload from it.
- **First slice:** yes

## Context

The agent step may be compromised. It reads untrusted ticket text and private code. Anything it can reach, an attacker can reach. A harness exit code is not a verdict. Pre-test (internal): Copilot CLI 1.0.112 exited 0 after denied tools.

## Decision

We give the agent step the model token and nothing else. Only a patch and a result file leave it.

- Environment: the model token plus fixed safe variables, built from an allowlist. No tracker or Git token. No `.git` folder.
- Tools: the adapter disables harness web tools. All MCP servers are off. No shell unless an exact framework command is allowed. Never `test_command` or any command that runs repo code (9.1).
- Files: the harness edits files in a throwaway export of the input commit. The core computes the patch. Internal: factory-base exported the base commit with its own throwaway `.git`.
- Input commit per run (6.7): intent run, the default-branch head. Spec run, the approved intent commit. Plan run, the approved spec commit. Build, the approved plan commit. `in/base.tar` holds the export.
- Patch format: `git diff --binary --full-index` against the input commit. Size cap: `caps.max_patch_bytes`.
- Hand-off: steps pass `in/` and `out/` as runner artifacts. Publish trusts only `out/patch` and `out/result.json` and treats both as data. It re-derives everything else.
- Publish applies the patch to a fresh clone. It validates paths and modes first. No symlinks, no binary hunks. It applies with hooks off, `core.symlinks=false` and no textconv. Then it re-runs every check (ADR-0014).
- Effect order: push the branch with a lease. Open or find the PR. Post the result marker. Move the state last.
- A new `[Human]` comment during a run does not stop it. Each run works on one fixed snapshot.
- Success comes from the check step, never from the exit code.

## Consequences

- Planted hooks, `.git` settings and credentials cannot leave the agent step.
- The agent gets no feedback from tests. The test log never enters `in/` (7.1).
- The model endpoint stays a channel for leaks. ADR-0015 narrows it.
- Builders need a patch-apply routine that does not need a `.git` folder in the export.
- Artifact size limits per host are unknown. A large export may not fit.

## Open Questions

- `OQ 44`: artifact size limits per host for `in/base.tar`.
- `OQ 62`: how the core computes the patch from `in/base.tar` without a `.git` folder, and the rename and mode rules.
