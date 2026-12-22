# ADR-0023: Harness Contract and Claude Code Headless

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 9.1, 9.2, 9.3 (Almanach repo)
- **First slice:** yes (Claude Code only; other harnesses later)

## Context

Harnesses differ in flags, permission defaults and CI records. The agent step may be compromised (principle 1). A harness exit code is not a verdict (principle 3). So the core needs one contract that every harness can meet, and one harness to start with.

## Decision

We use a lowest-common-denominator harness contract. The slice runs Claude Code headless with `claude -p`.

The contract (9.1). Every adapter must provide:

- Prompt from a file. Ticket text in a delimited data block.
- Files out: the harness edits a throwaway export of the input commit. The core computes the patch.
- Exit code recorded, never trusted alone. Success comes from the check step.
- No network except the model endpoint, where the runner can enforce it. No web fetch, no MCP.
- No shell unless allowed, and only for exact framework commands. Never `test_command`.
- No credentials except the model token.
- Deny by default: anything that needs approval is denied when nobody is present.
- Structured events where available. Pinned version, with a warning on drift.

**Allowlist syntax.** One entry per line: `shell(<exact argv>)`, `shell(prefix:<argv prefix>)`, or `read`, `edit`, `write`. The core refuses prefix entries for interpreters and runners (`python`, `uv`, `node`, `bash` and others). The adapter refuses any entry it cannot map.

**Claude Code for the slice (9.2).** `claude -p` with `--allowedTools`, `--bare` and `--output-format` [S-7463]. From v2.1.302, `-p` is Manual by default and denies calls that need approval [S-7463]. Auth: `ANTHROPIC_API_KEY` [S-7463]. Forbidden: `--dangerously-skip-permissions`, `bypassPermissions`, and `--permission-prompt-tool` (a Choice).

**`--bare` rule (9.3).** Try bare mode first, with framework commands through `--plugin-dir` or `--append-system-prompt-file`. If they do not load, run without `--bare`. Then the config scan also reads `.claude/settings.json` and `.mcp.json` and fails on any MCP server or unlisted hook. The adapter records which mode passed.

**Project instructions.** The core builds `CLAUDE.md` content into one data-wrapped file for `--append-system-prompt-file`.

Every adapter ships with a recorded attack-test run for its pinned version.

## Consequences

- Other harnesses must pass the same contract test before joining (`ext-harnesses.md`).
- Codex cannot run framework shell commands until a mapping exists (OQ 24).
- A strict allowlist costs flexibility. BMad cannot run under it today (ADR-0024).
- Whether bare mode loads framework commands is untested.

## Open Questions

- OQ 23: do framework commands load in `--bare` mode?
- OQ 24: Codex `--trust`, containers and shell mapping.
- OQ 20: Copilot allowlist exception. The adapter never combines the two flags.
- OQ 13: interactive start per harness. Not in records.
- OQ 49: tool-free model call per harness. Not in records.

## Spike Results (2026-12-18)

From spikes S2 and S4 (`docs/spikes/`):

- Cloud runs use `claude -p --bare`. Bare mode reads auth only from `ANTHROPIC_API_KEY` or an `apiKeyHelper`, never from a login. The agent container gets a placeholder key. The egress proxy swaps in the real key (ADR-0015).
- Skills still load in bare mode as `/skill-name`. OpenSpec 2.0.0 ships skills, so no `--plugin-dir` is needed. Not yet confirmed by a run with a key.
- Bare mode turns on `Bash`, `Edit` and `Read` by default. The adapter always passes an explicit tool list.
- `--allowedTools` takes many values. The adapter puts the prompt first, or after `--`.
- Without `--bare`, a repo's hooks run and its `.mcp.json` servers start, with no prompt (confirmed). User-level allow rules also apply, so `--allowedTools` is not a boundary on a developer machine.
- Claude Code retries a failed model call with backoff for minutes. The step timeout must allow for it.
