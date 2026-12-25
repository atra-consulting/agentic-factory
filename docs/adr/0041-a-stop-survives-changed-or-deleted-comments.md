# ADR-0041: A Stop Survives Changed or Deleted Comments

- **Status:** Proposed
- **Date:** 2026-12-25
- **Design source:** `docs/factory/02a-slice-lifecycle.md`, sections 7.6 and 8.2
- **First slice:** yes
- **Changes:** ADR-0040: adds a second source for a stop, sets the write order, and widens the edit refusal
- **Approved by:** not yet

## Context

A stop must hold until a person in `gate1_actors` resets the ticket (ADR-0040). The guard learns about it from the `stop` comment only. A person who can change comments and labels can edit or delete that comment, move the label back, and start a run (GH-68). The label history is a second record, and editing comments does not change it.

## Decision

We take a stop from the comments **and** from the label history, and we write the label history first.

- **Second source:** the ticket is stopped if the stopped label was added after the last reset, by anyone. No `stop` comment is needed. A person's stop counts like the bot's (design 7.6). A move to `build_failed` adds no stopped label and resumes as before.
- **Write order:** every terminal stop (guard, publish, failure job) adds the stopped label first and posts the comment second.
- **Failure job:** a terminal stop moves to stopped whatever the current state is. The `expect_from` check stays for all other moves, `build_failed` included.
- **Order of events:** the guard compares positions in the sorted label history, not timestamps.
- **Reset:** unchanged. A person in `gate1_actors` removes the stopped label. If someone else removed it, that person adds it and removes it again.
- **No repair:** the guard does not add the label back. It ignores the trigger (exit 10) and says why in the log.
- **Edited bot comments:** on a ticket with a factory label, `decide` also refuses a bot comment that has no marker, was created since the reset and was edited. A comment with a marker is refused as today.
- **Publish:** `reverify` reports a stop from either source.
- **Order of checks:** the label history comes first. A stopped ticket gets no new `stop` comment for a later edit.

## Consequences

- Editing or deleting comments no longer restarts a ticket whose stop reached the label history.
- A crash between the two writes leaves a stopped label without a comment. The ticket stays stopped.
- Anyone who can add labels can stop a ticket until a Gate 1 reset.
- A stale failed job now moves a ticket to stopped. Today its comment already halts that ticket.
- A stopped ticket with its label removed looks active. Only the run log says it is stopped.
- An edit of any bot comment now stops a factory ticket. This includes a bot account that other tools share, such as other workflows with `GITHUB_TOKEN`. Use a dedicated bot account.
- If GitHub moves `updatedAt` for reasons other than an edit, more tickets stop (spike S3, open).
- As today, a person who leaves `gate1_actors`, or a failed team lookup, voids their resets for that run.
- **Not covered:** a failed label add during a stop, followed by deletion of the comment.
- **Not covered:** a deleted `start` comment still frees the run lock and lowers the daily run count. It needs its own ticket and ADR.
- **Not covered:** changing the label mapping in the config, or renaming or deleting the stopped label in the repo, may hide older events.
- Both programs change together (ADR-0035).

## Alternative

The guard could add the removed label back, so the ticket shows it is stopped and one removal resets it. We reject that: a failed team lookup would then write a new, lasting stop.

## Open Questions

- Does GitHub keep old `labeled` events under the old name after someone renames or deletes the label? Not checked. Check it before approval: if not, a person with write access still gets around the stop.
