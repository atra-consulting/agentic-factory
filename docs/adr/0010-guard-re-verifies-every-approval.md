# ADR-0010: Guard Re-Verifies Every Approval

- **Status:** Proposed
- **Date:** 2026-12-18
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 6.6, 6.7, 7.2 and 7.5 (Almanach repo)
- **First slice:** yes (`four_eyes: false` is later)

## Context

A gate is a ticket state move by a person. The move names no version. A trigger, a comment or a bot move must never pass a gate. Tracker admins can change roles, so Gate 1 protects against the agent, not against admins. The design needs one place that decides, from facts it reads itself.

## Decision

We make the guard the only decider. Triggers are hints.

- The trigger carries the ticket key and two optional hints. The guard checks the key against `key_pattern`. It reads every actor from the tracker and host APIs, never from a payload. It derives the event kind from history (6.6).
- Gate 1 (7.2): the guard checks the actor is a person, not the bot, and is in `gate1_actors`. It posts a `gate1` marker with the actor and `tickethash`.
- A later change to summary or description stops the run. A person moves the ticket to backlog, edits it and starts again.
- Before a plan or build run (7.5), the guard checks all of these:
  - Kill switch off. The run's ref is the default branch. The state fits the run.
  - The latest `spec` marker (and `plan` marker for a build) is by the bot, unedited and complete.
  - The ticket hash matches the `gate1` marker.
  - The branch head equals the commit in the latest marker. Each approved commit is exactly one commit, and it only adds that phase's files in one change folder.
  - The hash in each marker matches the files at its commit.
  - An approver in the right list moved the ticket out of the review state, after the latest marker. The actor is not the bot.
  - No authorized `[Human]` comment sits between the marker and the move. If one does, the move is void.
- Four eyes (`gates.four_eyes: true` by default): the plan approver differs from the spec approver and the Gate 1 actor. Nobody approves a local file they posted. Git author data is never used.
- Publish re-runs the guard logic and compares `ref`, `base`, `input`, `intent`, `spec`, `plan`, `framework`, `change`, `tickethash`, `approver` and `phase` with `in/guard.json`. Any difference stops the run. It takes commit SHAs from its own re-run and re-checks the approval right before the push (6.7).
- The guard never makes a gate move. A comment such as "approve" never passes a gate.

## Consequences

- Approvals are bound to commits. Any other push to the ticket branch voids them.
- A ticket edit costs a stop and a new Gate 1.
- Four eyes does not separate the requester from the spec. The plan approver is the second pair of eyes.
- A person who reads an older link may approve a newer file. The design narrows the window and does not close it.
- Builders write the guard as a pure function with a pass case and a fail case for every transition row.
- Whoever manages an approver group controls its gate. The design prefers `users:` lists.

## Open Questions

- `OQ 1`: should the approver confirm the commit, for example with `approve <hash>`? Settle before go-live.
- `OQ 36`: who may add gate labels on GitHub Issues, and how does the guard check the actor's permission?
- `OQ 61`: the snapshot schema and the order when several transition rows match.
