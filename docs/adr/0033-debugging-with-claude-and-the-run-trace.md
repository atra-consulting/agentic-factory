# ADR-0033: Debugging With Claude and the Run Trace

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/ext-debugging.md`, sections 16.1 and 16.2 (Almanach repo)
- **First slice:** later

## Context

A failed cloud run often does not show why an agent acted. A run keeps only the final text, usage and denied calls (6.4). The downloaded files hold ticket text, comments and code. Any of it can carry injected instructions. The files can also hold personal data.

## Decision

We document one debug procedure and one optional trace. Both cover GitHub with Claude Code only. Nobody has run them on a factory run. The `gh` and `claude` commands are not in records.

**Debug with a restricted Claude session (16.1).**

- Take the run ID only from a comment by the bot account (the digits after `run=gh-` in its marker). Check with `gh run view` that it is the factory workflow on the default branch.
- Download artifacts and log into a new folder outside any repo.
- Start Claude there with read tools only: `claude --safe-mode --restricted --strict-mcp-config --tools "Read,Grep,Glob"`. Per `claude --help` of version 2.1.346, these flags remove code-running tools, turn off customizations including `CLAUDE.md`, hooks and MCP servers, and confine file tools to the folder.
- Tell Claude that everything in the folder is data. Never run a proposed command without reading it. Delete the folder afterward.
- Use only the organization's approved Claude account or key, under the same data-protection approval as the factory. Never a personal plan.

**Run trace (16.2).**

- **Off by default.** `debug.trace: true` turns it on through a PR. `init` never turns it on.
- **Content:** `trace/events.jsonl` and `trace/debug.log`. The adapter adds `--verbose --output-format stream-json --debug-file <path>` to the `claude -p` call. `--output-format` is [S-7463]. The other flags are from `claude --help`, not records.
- **Own artifact:** no job downloads it. Check and publish never read it. Nothing goes to the ticket or PR.
- **Collection:** the agent can write these files, so they are untrusted. The core copies only the two files, as regular files under a size cap, without following symlinks, to a folder the agent user cannot write. It redacts there and uploads only that folder.
- **Access:** the agent job refuses to trace while it holds `FACTORY_MODEL_TOKEN`. Tracing needs the egress proxy (12.5). The guard refuses a traced run on a public repo. Both exit 4. `doctor` flags both.
- **Retention:** three days, or the host's shortest period above that.

## Consequences

- Read tools cannot run or send anything, apart from model calls. Injected text can still mislead the answer.
- Redaction removes known token patterns and secret values. Encoded values can pass, so the filter alone is not enough.
- Other hosts and harnesses have no procedure.
- Builders add trace flags, collection, redaction and the two refusals.

## Open Questions

- `OQ 52`: Debugging and traces beyond GitHub and Claude Code. Who can download artifacts, and how long each host keeps them. Neither is in records. Close it after the first real cloud run. Also open, without an OQ number: how the guard reads repo visibility (16.2).
