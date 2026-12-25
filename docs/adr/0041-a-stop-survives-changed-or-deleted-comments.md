# ADR-0041: A Stop Survives Changed or Deleted Comments

- **Status:** Proposed
- **Date:** 2026-12-25
- **Design source:** `docs/factory/03-reference.md`, section 7.6; `docs/factory/02a-slice-lifecycle.md`, section 8.2
- **First slice:** yes
- **Changes:** ADR-0040: adds a second source for a stop, changes the order of a stop's writes and state move, and widens the edit refusal
- **Approved by:** Karsten Silz, 2026-12-25

## Context

A stop must hold until a person in `gate1_actors` resets the ticket (ADR-0040). The guard learns about it from the `stop` comment only. A person who can change comments and labels can edit or delete that comment, move the label back, and start a run (GH-68). The label history is a second record, and editing comments does not change it.

## Decision

We take a stop from the comments **and** from the label history.

- **Second source:** the ticket is stopped if the stopped label was added after the last reset, by anyone. No `stop` comment is needed. A person's stop counts like the bot's (design 7.6). A move to `build_failed` adds no stopped label and resumes as before.
- **Writes of a terminal stop** (guard, publish, failure job), in this order: add the stopped label; post the comment, also if the add failed; remove the other factory labels; then report any error. Every other state move keeps the order of ADR-0040: remove, then add.
- **YouTrack:** adding the value replaces the old one. The removal step reads the labels again first.
- **Failure job:** a terminal stop moves to stopped whatever the current state is. The `expect_from` check stays for all other moves, `build_failed` included.
- **No other move removes a stop:** a move to any other state is refused (exit 2) if the ticket has the stopped label.
- **Order of events:** the guard compares positions in the sorted label history, not timestamps.
- **Reset:** unchanged. A person in `gate1_actors` removes the stopped label. If someone else removed it, that person adds it and removes it again.
- **No repair:** the guard does not add the label back. It ignores the trigger (exit 10) and says why in the log.
- **Edited bot comments:** on a ticket with a factory label, `decide` also refuses a bot comment that has no marker, was created since the reset and was edited. A comment with a marker is refused as today.
- **Publish:** `reverify` reports a stop from either source.
- **Order of checks:** the label history comes first. A stopped ticket gets no new `stop` comment for a later edit.

## Label History on GitHub

Tested on 2026-12-25 with a temporary label on issue #70, reading the REST timeline:

- A rename adds no event. Old events keep the old name.
- A delete keeps the old events. It adds an `unlabeled` event with the current name and the person who deleted the label.
- A new label with the old name changes no old event.

So a rename or delete does not hide a stop. A delete by a person outside `gate1_actors` is no reset.

## Consequences

- Editing or deleting comments no longer restarts a ticket whose stop reached the label history.
- A crash after the label add leaves a stopped ticket, with or without a comment.
- Anyone who can add labels can stop a ticket until a Gate 1 reset.
- A stale failed job now moves a ticket to stopped. Today its comment already halts that ticket.
- A stop that a person sets during a guard run holds from the next move or read. A run that has already started still costs tokens; publish refuses it.
- A stopped ticket with its label removed looks active. Only the run log says it is stopped. This includes a Gate 1 actor who adds `intent`: nothing happens on the ticket.
- **Rollout:** a ticket that someone restarted without a reset halts at its next trigger, and a run in flight fails at publish. A Gate 1 actor adds the stopped label and removes it. `docs/setup/github.md` must say so.
- If a `gate1_actors` person deletes the stopped label from the repo, that resets every ticket that carries it.
- After a rename of the stopped label, removing the new name is no reset. Restore the name first.
- An edit of any bot comment now stops a factory ticket. This includes a bot account that other tools share, such as other workflows with `GITHUB_TOKEN`. Use a dedicated bot account.
- If GitHub moves `updatedAt` for reasons other than an edit, more tickets stop (spike S3, open).
- As today, a person who leaves `gate1_actors`, or a failed team lookup, voids their resets for that run.
- **Not covered:** the label add and the comment both fail; or the add fails and someone then deletes the comment.
- **Not covered:** a deleted `start` comment lowers the daily run count and frees the run lock. A deleted `test_failed` comment lets an old comment start a run again. Both need one follow-up ticket and ADR.
- **Not covered:** changing the label mapping in the config hides older events.
- Both programs change together (ADR-0035).

## Alternative

The guard could add the removed label back, so the ticket shows it is stopped and one removal resets it. We reject that: a failed team lookup would then write a new, lasting stop.

## Open Questions

- YouTrack matches history by the value's name. What does its history show after someone renames the `Stopped` value? Not tested. YouTrack is not ready to go live (ADR-0039).
