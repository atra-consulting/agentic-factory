# ADR-0042: The Failure Job Counts Only Results of Its Own Run

- **Status:** Proposed
- **Date:** 2026-12-25
- **Design source:** `docs/factory/03-reference.md`, section 11.4; section 8.8
- **First slice:** yes
- **Changed by:** [ADR-0047](0047-a-crashed-run-always-records-a-stop.md): records a crash in two cases listed as not covered.
- **Approved by:** Karsten Silz, 2026-12-25

## Context

The failure job posts nothing if a bot result marker already has the run's run key. The run key can stay the same across a reset, when no human comment and no approved commit is part of it. Then a result from an older run hides a crashed run (GH-74). The ticket then looks active, and no `stop` records the crash.

## Decision

We let a result marker count only if it was posted after the `start` marker of the same workflow run.

- **Run value:** the guard job outputs its `run` value, `<GITHUB_RUN_ID>-<attempt>`. The failure job reads it as `FACTORY_RUN`.
- **Own start:** the newest unedited bot `start` marker with this run key and exactly this `run` value.
- **Counts:** an unedited bot result marker with this run key, later in the comment list than the own start.
- **No own start**, also when `FACTORY_RUN` is empty or malformed: no result counts. The failure job records the stop (fail closed).
- **Changes outside the failure job:** one guard output, one line in the workflow template, and `FACTORY_RUN` in the environment allowlist of the failure job. Both programs change.
- **Unchanged:** which exit codes post a stop, the stop's fields and writes (ADR-0041), and every guard decision.

"Re-run failed jobs" keeps the guard's outputs, so the own start stays the same. "Re-run all jobs" runs the guard again and gets a new one.

## Why Not the Options in GH-74

- **Ignore results from before the last reset:** the failure job would then have to work out resets. That needs the label history and the role members. A failed team lookup voids a reset, and the old result would hide the crash again.
- **Match the run ID:** "Re-run all jobs" keeps the run ID, so a result of an earlier attempt would still hide a new crash. Matching the whole `run` value of the result fails the other way: after "Re-run failed jobs", a result of attempt 1 would not count, and a finished run could get a terminal stop.
- **Match the own start by run ID with any attempt:** needs no guard output. But if the newest `start` is edited or deleted, an older one takes its place and hides the crash.

## Consequences

- Both paths in GH-74 record the stop. A reset plays no part in the rule.
- A deleted or edited own `start` means the job records a stop.
- **New harm:** publish posted its result, the move to the review state failed, and someone deleted or edited the own `start`. Today the job stays silent and a later guard run finishes the move. With this rule the ticket is stopped, and only a Gate 1 reset recovers.
- A repeated job attempt that the guard did not run again stays silent about an older stop of the same start. This also holds after a reset. A stale re-run does not stop a freshly reset ticket.
- The Go port of the failure job (GH-40) must follow this rule.
- **Not covered:** the guard posts `start` and then fails before it writes its outputs, for example in the code download. The failure job has no run key and posts nothing.
- **Not covered:** a later step such as an artifact upload fails after the job wrote `exit=0`. The failure job finds no failed code and posts nothing.
- **Not covered:** deleted `start` or `test_failed` comments in the guard (GH-71).

## Open Questions

None.
