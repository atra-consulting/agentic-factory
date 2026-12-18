# ADR-0026: Local Mode Uses a Dedicated Clone, a Container and Promotion

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 8.3, 8.4; `docs/factory/02b-slice-runtime.md`, sections 11.2, 11.3 (Almanach repo)
- **First slice:** later

## Context

A local run has weaker guardrails than the cloud. The agent runs as the user and sees the user's environment. The credentials of gate approvers can pass gates. The design must keep local runs from becoming a way around the gates.

## Decision

We run local sessions with these rules.

- **Dedicated clone.** The clone lives outside the person's own repo. The core fetches the ticket with the person's tracker token and writes a context file outside the clone. It starts the harness interactively.
- **Clean environment.** The harness gets the model token and fixed variables. The tracker token stays in the core process. Credential helper, SSH agent and `gh` forwarding stay off.
- **Boundary.** The harness runs under a separate UID or in a dev container. This is required for anyone in `gate1_actors`, `intent_approvers`, `spec_approvers`, `plan_approvers` or CODEOWNERS. It is recommended for others.
- **Patch export.** The container or UID exports a patch. The host core applies it with the 6.7 rules to a separate clone that the container cannot write. Pushes come only from that clone.
- **Never** the default branch. Never bot tokens.
- **Promotion run.** `factory publish --local` pushes a spec or plan to `factory-local/<KEY>-spec` or `-plan`. A CI promote run then rebuilds it as the bot (ADR-0025).
- **Dev container (11.3).** Runs Claude Code in Docker [S-7510]. With skipped permissions, it does not stop exfiltration of anything inside it, including `~/.claude` credentials [S-7510]. Use it only with trusted repositories. Avoid mounting host secrets. The factory reuses the default-deny firewall pattern [S-7509].
- **Claude Desktop** is refused for approvers. It runs as the user, loads user-level connectors and has no flags. `doctor` checks this.
- Logs and state live outside the repo. `git` runs without hooks, fsmonitor or pager.

## Consequences

- Approvers get a real boundary, at the cost of a container or second user account.
- Codex in a container depends on the container granting bwrap capabilities [S-7471] (OQ 24).
- Local runs still weigh less than cloud runs. The guard re-verifies every promoted file.
- Builders must write the container setup, attack test 24 and the Desktop check in `doctor`.

## Open Questions

- OQ 54: is Desktop only a local, interactive channel, or can it run phases?
- OQ 53: how a local run on Windows gets its boundary.
- OQ 24: Codex in a container.
- OQ 13: interactive start per harness.
- OQ 11, OQ 12: local token and mirror integrity.
