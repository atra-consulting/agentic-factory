# ADR-0011: Markers and Run Keys

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, section 8.7; `docs/factory/03-reference.md`, section 8.8 (Almanach repo)
- **First slice:** yes (crash recovery by `attempt` is later)

## Context

Comments are not a reliable queue. Deliveries repeat. GitHub comments can be edited or deleted [S-7492]. Comment order is not guaranteed. The factory has no database. It needs state that survives repeats, crashes and loops.

## Decision

We keep state in bot comments. Each run re-derives state from markers, history and commits. Idempotency comes from state, not from delivery IDs.

- Trust: the guard trusts a marker of a bot kind only if the configured bot account wrote it and it is unedited. It reads person kinds (`local-qa`, `local-spec`, `local-plan`) only if unedited, and only as data. A person who types `[AI]` writes a human comment.
- Grammar (8.8): one marker per comment, on the last non-empty line, from column 1.
  - `FACTORY v1` then `name=value` fields. Values are URL-encoded, no spaces. Lists use commas. `-` means empty.
  - An unknown version or kind, a missing, unknown or duplicate field stops the run.
- Kinds: `start`, `gate1`, `assess`, `questions`, `assumptions`, `intent`, `spec`, `plan`, `gate2`, `gate3`, `gate4`, `build`, `test`, `stop`, `local-qa`, `local-spec`, `local-plan`. All carry `kind`, `key`, `phase`. Bot kinds also carry `run` and `runkey`.
- `stop` has a `reason` from a fixed list, never free text.
- Run key: the first 16 hex digits of sha256 over `key|phase|input|approved`.
  - `input`: ID of the newest authorized human comment or changes-requested review, or `-`.
  - `approved`: the commit in the latest valid gate marker.
  - Bot comments, labels, moves and pushes never change it. So a bot input starts no new run.
- A run key is unprocessed while no result marker carries it. Result markers: `assess`, `questions`, `assumptions`, `intent`, `spec`, `plan`, `build`, `test`, `stop`.
- Lock: the guard posts `start` with `attempt` and `expires` (Unix seconds) before the agent step. A live `start` for the same run key means exit 10 and no post. Default expiry: twice the sum of the job timeouts.
- An expired or missing `start` with no result allows a re-run with `attempt` plus one, started by a person. Crashed runs count toward the daily cap.
- Publish re-reads the comments right before it posts. A live `start` or a result marker for the same key from another run stops it.
- Agent text may not start a line with `FACTORY v` or `[AI]` (check step).

## Consequences

- Duplicates and loops end with exit 10 and no comment.
- Hand edits to a bot comment stop the next run.
- One run per ticket uses the runner's concurrency feature where one exists. The `start` marker narrows the double-run window and does not close it.
- Jira needs a plain-text rule for markers. Jira does not go live until it exists.
- Builders implement the grammar once, with a strict parser and tests for each rejection.

## Open Questions

- `OQ 9`: loop prevention in Jira Automation, Bitbucket and GitLab. No actor-filter records.
- `OQ 15`: GitHub retry and redelivery behavior.
- `OQ 31`: per-ticket concurrency on GitHub and GitLab.
- `OQ 45`: Jira ADF to plain text, for marker extraction and `tickethash`.
