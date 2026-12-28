# ADR-0016: Protected Paths, Forbidden Flags and Config Scan

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/03-reference.md`, section 8.6; `docs/factory/02b-slice-runtime.md`, sections 9.1, 9.3 and 12.8
- **First slice:** yes
- **Changed by:** ADR-0035: core language; ADR-0038: regex syntax
- **Changed by:** [ADR-0057](0057-a-linked-claude-folder-fails-the-config-scan.md): the scan also fails a link or submodule named `.claude`.

## Context

A compromised agent can loosen its own limits. It can edit CI files, harness config, lockfiles or build scripts that later steps run. A permissive flag or a repo config file can switch off approvals. Claude Code without `--bare` runs project hooks and connects `.mcp.json` servers with no trust prompt [S-7463]. A hook could then approve calls that Manual mode would deny *(inference)*.

## Decision

We block these changes with config lists and a scan. People change the lists through a reviewed PR.

- Protected paths: a regex list in `.factory/config.json`, added to a shipped list. It covers `.factory/`, CI files, CODEOWNERS, harness config names, framework setup files, container files, build files and lockfiles.
  - Matching: Python `re.search`, case-insensitive, after NFKC normalization.
  - Any change under a protected path fails the check. Exception: in spec and plan runs, a framework's `doc_paths` may change, and only its own files (10.2).
  - Harness config names stay protected even inside `doc_paths`. The core list cannot be shortened by config.
  - Build runs write only under `build_paths`.
- Forbidden flags and env: per-harness lists in config, added to shipped lists. Checked before start.
  - `--flag` matches `--flag`, `--flag=<any>` and `--flag <any>`. Short aliases need their own entry.
  - An empty `forbidden_env` value means the variable must be unset. A non-empty value must match exactly.
  - Framework blocks add to the lists and never remove.
  - `--permission-prompt-tool` and `--assisted-approval` are forbidden by Choice. The Claude list also has `--dangerously-skip-permissions` [S-7509, S-7510].
- Allowlist syntax (9.1): the core refuses prefix entries for interpreters and runners such as `python`, `uv`, `node`, `bash`. The adapter refuses to run on an entry it cannot map.
- Harness config scan: config that would loosen permissions stops the run, for example a project policy that allows all, or Cursor `approvalMode: unrestricted` [S-7477].
  - Claude Code: try `--bare` first. If framework commands do not load, run without it. Then the scan also reads the base export's `.claude/settings.json` and `.mcp.json`. It fails on any MCP server and on any hook not in `harness.project_config_allow`.
  - The adapter records which mode passed.
  - `--bare` still reads settings files, so the scan applies there too *(inference)*.

## Consequences

- CODEOWNERS review on `.factory/` is the real control for the lists [S-7505].
- Unknown future flags are residual risk.
- A framework that needs a prefix entry, such as BMad with `uv:*`, cannot run.
- Every harness adapter ships with a recorded attack-test run for its pinned version.
- Builders keep the core list of harness config names in code, outside config.

## Open Questions

- `OQ 23`: do framework commands load in bare mode? Untested. The slice uses the rule above.
- `OQ 24`: how the factory allowlist maps to Codex shell commands, and `--trust`.

## Spike Results (2026-12-18)

Spike S2 confirmed threat T15: without `--bare`, a repo's `PreToolUse` hook ran and a repo `.mcp.json` server started in `claude -p`, with no prompt. Cloud runs use `--bare` (ADR-0023). Any run that is not bare must fail the config scan on any repo hook or MCP server. Attack test 19 covers both.
