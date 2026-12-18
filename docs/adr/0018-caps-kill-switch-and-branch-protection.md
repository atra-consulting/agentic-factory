# ADR-0018: Caps, Kill Switch and Branch Protection

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02b-slice-runtime.md`, sections 12.9, 12.10 and 12.11 (Almanach repo)
- **First slice:** yes (the provider budget and the project CI rules are go-live items)

## Context

A looping ticket, a large ticket or a stuck agent costs time and money. Harness caps are weak: Copilot's credit cap is soft (pre-test, internal), and Codex, Cursor and OpenCode caps are not in records. Plausible but wrong code reaches Gate 5, so the merge must stay with people.

## Decision

We limit cost, give people a stop, and keep people at the merge.

- Caps: every step has a timeout (`caps.step_minutes`). `caps.max_turns` limits a harness call (Claude `--max-turns` [S-7518]). Defaults are Choice values, not measured.
  - Run caps count only runs that posted a `start` marker. Ignored triggers cost nothing. Crashed runs count once they posted `start`.
  - Per ticket, the guard counts markers. Per repo, it lists runs through the runner API, filtered by key. A looping ticket hits a hard stop.
- Go-live requirement: a provider-side budget on the model token.
- Kill switch, two speeds:
  - Fast, one ticket: a person with tracker rights sets the ticket to stopped. It acts at the next check, at run start or before the next write.
  - Slow, global: `enabled: false` in `.factory/config.json`, through a reviewed PR to the default branch.
  - Revoking the model token stops all agent steps at once.
  - Only a person leaves the stopped state.
- Branch protection: the factory never pushes the default branch. Only people merge. The factory never sets done.
  - Required checks: the factory status plus the project's own checks. Skipped required checks count as passing [S-7519], so project checks are never skipped.
  - Code-owner review for code paths. `factory/*` stays outside default-branch protection. Only the bot may force-push there.
- Go-live blocker: project CI runs agent code. A workflow that can run on `factory/*` or `factory-local/*` runs on the egress-restricted runner or waits for a person's approval. It gets no secrets and a read-only token (`contents: read`). `doctor` checks this through the host API.
- No `pull_request_target` for anything that runs PR code [S-7492]. No CI caches in factory jobs.

## Consequences

- Cost has a ceiling per ticket and per repo. It has no hard money cap until the provider budget exists.
- Branch protection does not bind admins by default [S-7519].
- A global stop needs a merge. A ticket stop does not.
- Builders count runs from markers, so ADR-0011 must ship first.

## Open Questions

- `OQ 10`: a hard money cap per harness, and listing runs by ticket key on each runner.
- `OQ 3`: merge enforcement on Bitbucket and GitLab.
- `OQ 5`: stale-approval dismissal on new commits, per host.
- `OQ 30`: admin bypass of branch protection.
- `OQ 40`: push rules for `factory/*` per host.
